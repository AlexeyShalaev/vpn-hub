"""Устройства участника."""

from __future__ import annotations

import time
from collections.abc import Sequence

from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.common.serializers import device_to_dict
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.limits import effective_device_limit, used_devices
from vpnhub.services.protection import require_changes
from vpnhub.services.provisioning import (
    PROVISIONED_VENDORS,
    ProvisioningService,
    record_pending_revoke,
    settle_pending_revoke,
)
from vpnhub.services.traffic import effective_online_window, peer_online


async def add_device(tx: UowTransaction, user_id: str, name: str, platform: str) -> m.Device:
    """Завести устройство в текущей транзакции с проверкой лимита пользователя."""
    if not name:
        raise BadRequest(key="device.name_required")
    used = await used_devices(tx.session, user_id)
    limit = await effective_device_limit(tx.session, user_id)
    if used >= limit:
        raise BadRequest(key="device.limit_reached", params={"used": used, "limit": limit})
    d = m.Device(user_id=user_id, name=name, platform=platform or "ios")
    tx.devices.add(d)
    await tx.session.flush()
    await tx.session.refresh(d)
    return d


class DeviceService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    async def list(self, user_id: str) -> list[dict]:
        async with self.uow.query() as tx:
            archived = await tx.servers.archived_ids()
            devices = await tx.devices.for_user(user_id)
            servers = await self._servers(tx, devices)
            names = {sid: server.name for sid, server in servers.items()}
            moved = {
                c.id
                for d in devices
                if d.app is None  # an app and a subscription link take the new address themselves
                for c in d.configs
                if c.handed_ip and c.server_id in servers and c.handed_ip != servers[c.server_id].ip
            }
            route = await self._routes(tx, devices)
            return [device_to_dict(d, archived, names, route.get(d.id), moved) for d in devices]

    async def _servers(self, tx: UowTransaction, devices: Sequence[m.Device]) -> dict[str, m.Server]:
        ids = {c.server_id for d in devices for c in d.configs}
        if not ids:
            return {}
        return {s.id: s for s in await tx.session.scalars(select(m.Server).where(m.Server.id.in_(ids)))}

    async def _routes(self, tx: UowTransaction, devices: Sequence[m.Device]) -> dict[str, str]:
        """Через какой сервер устройство сейчас выходит в интернет: id устройства → id сервера.

        Приложение держит ключи всех серверов и проверяет их, поэтому свежий handshake бывает сразу
        на нескольких. Маршрут — тот, где больше скорость, при равенстве — где замер новее.
        """
        owner = {c.id: d.id for d in devices for c in d.configs}
        if not owner:
            return {}
        states = await tx.session.scalars(
            select(m.TrafficPeerState).where(
                m.TrafficPeerState.server_id.in_({c.server_id for d in devices for c in d.configs}),
                m.TrafficPeerState.device_config_id.in_(owner),
            )
        )
        now, window = time.time(), effective_online_window(self.settings)
        best: dict[str, tuple[float, float, str]] = {}
        for st in states:
            if not st.device_config_id or not peer_online(st, now, window):
                continue
            rank = (st.rx_speed + st.tx_speed, st.last_handshake or st.last_at, st.server_id)
            device_id = owner[st.device_config_id]
            if device_id not in best or rank > best[device_id]:
                best[device_id] = rank
        return {device_id: server_id for device_id, (_, _, server_id) in best.items()}

    async def limit_info(self, user_id: str) -> dict:
        """Занятость/лимит устройств пользователя для отображения на экране устройств."""
        async with self.uow.query() as tx:
            return {
                "used": await used_devices(tx.session, user_id),
                "limit": await effective_device_limit(tx.session, user_id),
            }

    async def create(self, user_id: str, name: str, platform: str) -> dict:
        async with self.uow.transaction() as tx:
            return device_to_dict(await add_device(tx, user_id, name, platform))

    async def delete(self, user_id: str, did: str) -> None:
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            d = await tx.devices.get(did)
            if not d or d.user_id != user_id:
                raise NotFound(key="device.not_found")
            refs = [
                (c.server_id, c.proto or "", c.client_id or "")
                for c in d.configs
                if c.vpn_type in PROVISIONED_VENDORS and c.client_id
            ]
        # durable: фиксируем долг на снятие И удаляем устройство в одной транзакции (атомарно).
        # Долг живёт на ServerProtocol → переживёт cascade-удаление DeviceConfig и снятие подстрахует sync.
        async with self.uow.transaction() as tx:
            d = await tx.devices.get(did)
            if not d or d.user_id != user_id:
                return
            await require_changes(tx, (c.server_id for c in d.configs))
            await record_pending_revoke(tx, refs)
            await tx.session.delete(d)  # cascade удалит DeviceConfig
        # Быстрый путь (best-effort). Устройство уже удалено: если сервер успели защитить или SSH
        # недоступен, ошибку не показываем — ключ остаётся в долге, его снимет sync.
        failed = await prov.revoke_on_servers(refs)
        confirmed = [ref for ref in refs if ref not in failed]
        if confirmed:
            async with self.uow.transaction() as tx:
                await settle_pending_revoke(tx, confirmed)
