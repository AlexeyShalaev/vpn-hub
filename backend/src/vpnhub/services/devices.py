"""Устройства участника."""

from __future__ import annotations

import builtins
import time
from collections.abc import Iterable, Sequence

from sqlalchemy import delete as sa_delete
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.common.programs import OWN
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
                for c in d.configs
                if d.app(c.program) is None  # an app and a subscription link take the new address themselves
                and c.handed_ip
                and c.server_id in servers
                and c.handed_ip != servers[c.server_id].ip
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
        async with self.uow.query() as tx:
            d = await tx.devices.get(did)
            if not d or d.user_id != user_id:
                raise NotFound(key="device.not_found")
            refs = self._refs(d.configs)
        # durable: фиксируем долг на снятие И удаляем устройство в одной транзакции (атомарно).
        # Долг живёт на ServerProtocol → переживёт cascade-удаление DeviceConfig и снятие подстрахует sync.
        async with self.uow.transaction() as tx:
            d = await tx.devices.get(did)
            if not d or d.user_id != user_id:
                return
            await require_changes(tx, (c.server_id for c in d.configs))
            await record_pending_revoke(tx, refs)
            await tx.session.delete(d)  # cascade удалит DeviceConfig
        await self._settle(refs)

    async def disconnect(self, user_id: str, did: str, program: str) -> None:
        """Отключить одну программу: её ключи и ссылка перестают работать, остальные на устройстве работают."""
        async with self.uow.transaction() as tx:
            d = await tx.devices.get(did)
            if not d or d.user_id != user_id:
                raise NotFound(key="device.not_found")
            configs = [c for c in d.configs if c.program == program]
            await require_changes(tx, (c.server_id for c in configs))
            refs = self._refs(configs)
            await record_pending_revoke(tx, refs)
            app = d.app(program)
            for row in [*configs, *([app] if app else [])]:
                await tx.session.delete(row)
            if program == OWN:  # nobody is there to read the answer
                await tx.session.execute(sa_delete(m.HelpRequest).where(m.HelpRequest.device_id == did))
        await self._settle(refs)

    async def leave(self, user_id: str, did: str, program: str) -> None:
        """Программа ушла сама. Устройство без других программ уходит вместе с ней."""
        async with self.uow.query() as tx:
            d = await tx.devices.get(did)
            others = d and ({app.program for app in d.apps} | {c.program for c in d.configs}) - {program}
        if others:
            await self.disconnect(user_id, did, program)
        else:
            await self.delete(user_id, did)

    @staticmethod
    def _refs(configs: Iterable[m.DeviceConfig]) -> builtins.list[tuple[str, str, str]]:
        return [
            (c.server_id, c.proto or "", c.client_id or "")
            for c in configs
            if c.vpn_type in PROVISIONED_VENDORS and c.client_id
        ]

    async def _settle(self, refs: builtins.list[tuple[str, str, str]]) -> None:
        """Быстрый путь (best-effort). Записи уже удалены: если сервер успели защитить или SSH
        недоступен, ошибку не показываем — ключ остаётся в долге, его снимет sync."""
        failed = await ProvisioningService(self.uow, self.settings).revoke_on_servers(refs)
        confirmed = [ref for ref in refs if ref not in failed]
        if confirmed:
            async with self.uow.transaction() as tx:
                await settle_pending_revoke(tx, confirmed)
