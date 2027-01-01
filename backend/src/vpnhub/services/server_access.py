"""Обзор доступа к серверу со стороны владельца.

Показывает, где сервер используется (пулы/группы) и кто им пользуется (пользователи + их
выданные конфиги), с возможностью переименовать/отозвать конкретный конфиг (пир).
"""

from __future__ import annotations

import contextlib
import json
import time

from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.core.i18n import request_lang, say
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import awg_profile
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.awg_profile import compatibility
from vpnhub.infra.provisioning.errors import ProvisioningError, localize
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import read_clients_table
from vpnhub.infra.provisioning.ssh import SshClient, SshError
from vpnhub.infra.security import decrypt_secret
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.client_gate import client_operation
from vpnhub.services.limits import used_clients
from vpnhub.services.protection import require_changes
from vpnhub.services.provisioning import PROVISIONED_VENDORS, ProvisioningService

# из material отдаём только публичное (приватные ключи/psk наружу не уходят).
# short_id/site публичны сами по себе — они видны в vless://-ссылке; нужны UI для формы Reality.
_PUBLIC_MATERIAL = ("server_public_key", "xray_public_key", "short_id", "site")


def _params(sp: m.ServerProtocol) -> dict | None:
    try:
        params = json.loads(sp.params_json) if sp.params_json else None
    except ValueError:
        return None
    return params if isinstance(params, dict) else None


class ServerAccessService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    async def _owned(self, tx: UowTransaction, owner_id: str, sid: str) -> m.Server:
        s: m.Server | None = await tx.servers.get(sid)
        if not s or s.owner_user_id != owner_id:
            raise NotFound(key="serverAccess.server_not_found")
        return s

    async def overview(self, owner_id: str, sid: str) -> dict:
        async with self.uow.query() as tx:
            await self._owned(tx, owner_id, sid)

            # пулы, в которые входит сервер
            pool_ids = set(await tx.pools.pools_with_server(sid))
            pools = []
            for pid in pool_ids:
                p = await tx.pools.get(pid)
                if p:
                    pools.append({"id": p.id, "name": p.name})

            # группы владельца, у которых есть доступ к серверу (через пул или напрямую)
            groups_out: list[dict] = []
            access_users: dict[str, set[str]] = {}  # user_id -> имена групп-источников
            for g in await tx.groups.for_owner(owner_id):
                g_pools = set(await tx.groups.pool_ids(g.id))
                via_pools = [p["name"] for p in pools if p["id"] in g_pools]
                srv_access = await tx.groups.server_access(g.id)
                direct = sid in srv_access
                if not via_pools and not direct:
                    continue
                via = say("say.via_pool", names=", ".join(via_pools)) if via_pools else say("say.via_direct")
                groups_out.append(
                    {
                        "id": g.id,
                        "name": g.name,
                        "via": via,
                        "vpns": srv_access.get(sid, []) if direct else [],
                    }
                )
                for mb in g.members:
                    if mb.user_id and mb.status == "active":
                        access_users.setdefault(mb.user_id, set()).add(g.name)

            # выданные конфиги на этом сервере: DeviceConfig ⋈ Device
            rows = (
                await tx.session.execute(
                    select(m.DeviceConfig, m.Device)
                    .join(m.Device, m.Device.id == m.DeviceConfig.device_id)
                    .where(m.DeviceConfig.server_id == sid)
                )
            ).all()
            configs_by_user: dict[str, list[dict]] = {}
            for cfg, dev in rows:
                configs_by_user.setdefault(dev.user_id, []).append(
                    {
                        "id": cfg.id,
                        "device": dev.name,
                        "platform": dev.platform,
                        "proto": cfg.proto or cfg.vpn_type,
                        "vpnType": cfg.vpn_type,
                        "clientName": cfg.client_name or "",
                        "status": cfg.status,
                    }
                )

            # объединяем: пользователи с доступом ∪ те, у кого уже есть конфиги
            users: list[dict] = []
            for uid in set(access_users) | set(configs_by_user):
                u = await tx.users.get(uid)
                if not u:
                    continue
                users.append(
                    {
                        "userId": u.id,
                        "name": u.name,
                        "phone": u.phone,
                        "hasAccess": uid in access_users,
                        "groups": sorted(access_users.get(uid, set())),
                        "configs": configs_by_user.get(uid, []),
                    }
                )
            users.sort(key=lambda x: (not x["hasAccess"], x["name"].lower()))

            return {"pools": pools, "groups": groups_out, "users": users}

    async def vpn_advanced(self, owner_id: str, sid: str, vtype: str) -> dict:
        """Advanced-режим по вендору VPN: контейнеры/протоколы (сырые параметры, публичные
        ключи) + пиры-клиенты. Приватные ключи и psk наружу не отдаём."""
        async with self.uow.query() as tx:
            s = await self._owned(tx, owner_id, sid)

            protocols = []
            for p in sorted((sp for sp in s.protocols if sp.vendor == vtype), key=lambda x: x.proto):
                params = None
                if p.params_json:
                    try:
                        params = json.loads(p.params_json)
                    except Exception:
                        params = None
                awg = compatibility(
                    p.proto,
                    params if isinstance(params, dict) else None,
                    p.image_version,
                    build_id=p.build_id,
                    build_image=p.build_image,
                    observed_image=p.observed_image,
                    new_fields_detected=p.error_code == "awg_unsupported",
                )
                if awg and awg["savedProfile"] == "unsupported":
                    params = None
                keys: dict[str, str] = {}
                spare: dict[str, str | bool] | None = None  # Hysteria2: the UDP range, and is it given out
                if p.material_encrypted:
                    try:
                        mat = json.loads(decrypt_secret(self.settings.secret_key, p.material_encrypted))
                        keys = {k: mat[k] for k in _PUBLIC_MATERIAL if mat.get(k)}
                        if mat.get("hop_ports"):
                            spare = {"range": mat["hop_ports"], "open": mat.get("hop_host") == s.ip}
                    except Exception:
                        keys = {}
                spec = pc.spec_by_id(p.proto)
                protocols.append(
                    {
                        "proto": p.proto,
                        "label": spec.label if spec else p.proto,
                        "container": p.container,
                        "port": p.port,
                        "state": p.state,
                        "installed": p.installed,
                        "running": p.running,
                        "error": localize(p.error, request_lang.get()),
                        "externalClients": p.external_clients,
                        "params": params,
                        "awgCompatibility": awg,
                        "keys": keys,
                        "sparePorts": spare,
                        # лимит числа конфигов (soft-cap владельца; null = без лимита) + текущая занятость
                        "maxClients": p.max_clients,
                        "usedClients": await used_clients(tx.session, p),
                    }
                )

            rows = (
                await tx.session.execute(
                    select(m.DeviceConfig, m.Device)
                    .join(m.Device, m.Device.id == m.DeviceConfig.device_id)
                    .where(m.DeviceConfig.server_id == sid, m.DeviceConfig.vpn_type == vtype)
                )
            ).all()
            clients = []
            for cfg, dev in rows:
                u = await tx.users.get(dev.user_id)
                clients.append(
                    {
                        "id": cfg.id,
                        "clientName": cfg.client_name or "",
                        "user": u.name if u else "",
                        "device": dev.name,
                        "proto": cfg.proto or "",
                        "clientIp": cfg.client_ip or "",
                        "clientId": cfg.client_public_key or cfg.client_id or "",
                        "status": cfg.status,
                    }
                )

            return {"vendor": vtype, "protocols": protocols, "clients": clients}

    async def _awg_protocol(
        self, tx: UowTransaction, owner_id: str, sid: str, proto: str
    ) -> tuple[m.Server, m.ServerProtocol]:
        s = await self._owned(tx, owner_id, sid)
        sp = next((p for p in s.protocols if p.proto == proto), None)
        if proto not in awg_profile.PROTO_PROFILE or sp is None or not sp.installed:
            raise BadRequest(key="server.protocol_not_installed")
        return s, sp

    async def awg_update_preview(self, owner_id: str, sid: str, proto: str, build_id: str | None) -> dict:
        """Same-profile build update: what changes before the owner confirms (read-only, no SSH)."""
        async with self.uow.query() as tx:
            _, sp = await self._awg_protocol(tx, owner_id, sid, proto)
            return awg_profile.update_preview(
                proto,
                _params(sp),
                build_id=sp.build_id,
                build_image=sp.build_image,
                observed_image=sp.observed_image,
                new_fields_detected=sp.error_code == "awg_unsupported",
                target_id=build_id,
                peers=await used_clients(tx.session, sp),
            )

    async def awg_migration_preview(self, owner_id: str, sid: str, proto: str) -> dict:
        """Cross-profile change preview (Legacy → 2.0, 2.0 → 3.1). Hub does not perform the migration."""
        async with self.uow.query() as tx:
            s, sp = await self._awg_protocol(tx, owner_id, sid, proto)
            label = pc.spec_by_id(proto).label
            rows = (
                await tx.session.execute(
                    select(m.Device.user_id)
                    .join(m.DeviceConfig, m.DeviceConfig.device_id == m.Device.id)
                    .where(
                        m.DeviceConfig.server_id == sid,
                        m.DeviceConfig.proto == label,
                        m.DeviceConfig.status.in_(("active", "suspended", "paused")),
                    )
                )
            ).all()
            installed = {p.proto for p in s.protocols if p.installed}
            preview = awg_profile.migration_preview(
                proto,
                _params(sp),
                new_fields_detected=sp.error_code == "awg_unsupported",
                configs=len(rows),
                users=len({uid for (uid,) in rows}),
                external_clients=sp.external_clients or 0,
                installed=installed,
            )
            if preview is None:
                raise BadRequest(key="server.protocol_not_installed")
            return preview

    async def external_clients(self, owner_id: str, sid: str, vtype: str) -> dict:
        """Живое чтение внешних клиентов (заведённых мимо панели) по SSH: живой список минус наши id.

        Amnezia/OpenVPN читают clientsTable в контейнере; Outline — access-key через Management API
        (clientsTable у него нет), поэтому там список берём из провизионера. AmneziaWG: живой список —
        пиры в конфиге и на работающем интерфейсе (у ключа, оставшегося после удаления конфига в Hub,
        строки clientsTable может не быть); имена — из clientsTable. Такие ключи можно отозвать."""
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            s = await self._owned(tx, owner_id, sid)
            rows = (
                (
                    await tx.session.execute(
                        select(m.DeviceConfig).where(m.DeviceConfig.server_id == sid, m.DeviceConfig.vpn_type == vtype)
                    )
                )
                .scalars()
                .all()
            )
            our_ids = {(c.client_public_key or c.client_id) for c in rows if (c.client_public_key or c.client_id)}
            protos = [p.proto for p in s.protocols if p.vendor == vtype and p.installed and p.running]
            # провизионеры для протоколов без clientsTable (outline) — с материалом, из БД
            api_provs = {
                p.proto: prov.loaded_provisioner(p)
                for p in s.protocols
                if p.vendor == vtype
                and p.installed
                and p.running
                and p.material_encrypted
                and pc.spec_by_id(p.proto).kind == "outline"
            }
            server = s

        if server.status != "online":
            raise BadRequest(key="serverAccess.server_offline")

        result: list[dict] = []
        try:
            async with SshClient(prov.creds(server)) as ssh:
                for pid in protos:
                    spec = pc.spec_by_id(pid)
                    try:
                        table = (
                            await api_provs[pid].list_clients(ssh)
                            if pid in api_provs
                            else await read_clients_table(ssh, spec)
                        )
                    except Exception:
                        table = []
                    names: dict[str, str] = {}
                    for row in table:
                        if cid := row.get("clientId"):
                            names[cid] = (row.get("userData") or {}).get("clientName") or ""
                    ids, revocable, live_only = list(names), False, set()
                    if spec.kind == "wireguard":
                        with contextlib.suppress(SshError, ProvisioningError):  # unreadable: table only
                            in_file, live = await AwgProvisioner(spec).peer_sets(ssh)
                            peers = in_file | live
                            # a clientsTable row without a peer cannot connect; a peer without a row can
                            ids = [cid for cid in ids if cid in peers] + sorted(peers - set(names))
                            revocable, live_only = True, live - in_file
                    ext = [
                        {"id": cid, "name": names.get(cid, ""), "revocable": revocable, "liveOnly": cid in live_only}
                        for cid in ids
                        if cid not in our_ids
                    ]
                    if ext:
                        result.append({"proto": pid, "label": spec.label, "clients": ext})
        except SshError as e:
            raise BadRequest(key="serverAccess.ssh_connect_failed", params={"error": str(e)}) from e

        return {"external": result}

    async def rename_client(self, owner_id: str, sid: str, config_id: str, name: str) -> dict:
        name = (name or "").strip()
        if not name:
            raise BadRequest(key="serverAccess.name_required")
        async with self.uow.transaction() as tx:
            await require_changes(tx, [sid], owner_id)
            cfg = await tx.session.get(m.DeviceConfig, config_id)
            if not cfg or cfg.server_id != sid:
                raise NotFound(key="serverAccess.config_not_found")
            cfg.client_name = name
            await tx.session.flush()
        return {"ok": True}

    async def revoke_client(self, owner_id: str, sid: str, config_id: str) -> dict:
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            await require_changes(tx, [sid], owner_id)
            cfg = await tx.session.get(m.DeviceConfig, config_id)
            if not cfg or cfg.server_id != sid:
                raise NotFound(key="serverAccess.config_not_found")
            device = await tx.devices.get(cfg.device_id)
            if device is not None and device.app(cfg.program) is not None:
                raise BadRequest(key="device.app_managed")
            vpn_type, proto, client_id, cfg_id = cfg.vpn_type, cfg.proto, cfg.client_id, cfg.id
            device_id, client_name = cfg.device_id, cfg.client_name
            await ProvisioningService.require_not_busy(tx, sid, [proto or ""])

        if (
            vpn_type in PROVISIONED_VENDORS
            and client_id
            and await prov.revoke_on_servers([(sid, proto or "", client_id)])
        ):
            raise BadRequest(key="serverAccess.revoke_unconfirmed")

        async with self.uow.transaction() as tx:
            await require_changes(tx, [sid], owner_id)
            obj = await tx.session.get(m.DeviceConfig, cfg_id)
            if obj is not None:
                await tx.session.delete(obj)
            owner = await tx.users.get(owner_id)
            tx.audit.add_event(
                at=time.time(),
                actor_kind="admin" if owner and await tx.admins.is_admin(owner_id) else "user",
                actor_id=owner_id,
                actor_name=owner.name if owner else "",
                type_=audit_types.ACCESS_REVOKE,
                target_kind="server",
                target_id=sid,
                owner_user_id=owner_id,
                meta_json=json.dumps(
                    {"vpn": vpn_type, "proto": proto, "deviceId": device_id, "clientName": client_name},
                    ensure_ascii=False,
                ),
            )
        return {"ok": True}

    async def revoke_external(self, owner_id: str, sid: str, vtype: str, proto_id: str, client_id: str) -> dict:
        """Revoke an AmneziaWG key that is on the server but has no config in the Hub.

        Such keys were added outside the panel or outlived their config (deleted in the Hub while
        the peer stayed on the live interface). Sync never revokes them by itself, because a key
        added by the Amnezia app is legitimate; the owner decides. Keys issued by the Hub are
        refused here: they go through revoke_client, which also deletes the config.
        """
        if proto_id not in pc.PROTOCOLS or pc.spec_by_id(proto_id).kind != "wireguard" or not client_id:
            raise BadRequest(key="serverAccess.external_revoke_not_supported")
        spec = pc.spec_by_id(proto_id)
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            await require_changes(tx, [sid], owner_id)
            s = await self._owned(tx, owner_id, sid)
            sp = next((p for p in s.protocols if p.proto == proto_id and p.vendor == vtype), None)
            if sp is None or not sp.installed or not sp.material_encrypted:
                raise BadRequest(key="serverAccess.external_revoke_not_supported")
            if await self._config_id(tx, sid, client_id) is not None:
                raise BadRequest(key="serverAccess.external_is_ours")
            await ProvisioningService.require_not_busy(tx, sid, [spec.label])
            if s.status != "online":
                raise BadRequest(key="serverAccess.server_offline")
            provisioner, creds = prov.loaded_provisioner(sp), prov.creds(s)
        if not isinstance(provisioner, AwgProvisioner):
            raise BadRequest(key="serverAccess.external_revoke_not_supported")
        try:
            with client_operation(sid, [proto_id]):
                async with SshClient(creds) as ssh:
                    if client_id not in await provisioner.list_peer_ids(ssh):
                        raise NotFound(key="serverAccess.external_not_found")
                    # a config being issued right now puts its key on the server before the Hub saves it
                    async with self.uow.query() as tx:
                        if await self._config_id(tx, sid, client_id) is not None:
                            raise BadRequest(key="serverAccess.external_is_ours")
                    await provisioner.revoke_client(ssh, client_id)
        except (SshError, ProvisioningError) as e:
            raise BadRequest(key="serverAccess.revoke_unconfirmed") from e
        async with self.uow.transaction() as tx:
            owner = await tx.users.get(owner_id)
            tx.audit.add_event(
                at=time.time(),
                actor_kind="admin" if owner and await tx.admins.is_admin(owner_id) else "user",
                actor_id=owner_id,
                actor_name=owner.name if owner else "",
                type_=audit_types.ACCESS_REVOKE,
                target_kind="server",
                target_id=sid,
                owner_user_id=owner_id,
                meta_json=json.dumps(
                    {"vpn": vtype, "proto": spec.label, "external": True, "clientId": client_id}, ensure_ascii=False
                ),
            )
        return {"ok": True}

    @staticmethod
    async def _config_id(tx: UowTransaction, sid: str, client_id: str) -> str | None:
        return await tx.session.scalar(
            select(m.DeviceConfig.id).where(m.DeviceConfig.server_id == sid, m.DeviceConfig.client_id == client_id)
        )

    async def set_paused(self, owner_id: str, sid: str, config_id: str, *, pause: bool) -> dict:
        """Ручная пауза/старт доступа по конфигу (владелец). Использует тот же suspend/resume-механизм,
        что и лимит трафика (Этап 3b), но помечает конфиг статусом "paused" — авто-реконсиляция лимита
        (status IN active/suspended) его НЕ трогает, поэтому ручная пауза не воюет с лимитом.
        """
        result = await self.set_paused_many(owner_id, sid, [config_id], pause=pause)
        if not result["ok"]:
            raise BadRequest(key="serverAccess.server_unreachable")
        return {"ok": True, "status": result["status"]}

    async def set_paused_many(self, owner_id: str, sid: str, ids: list[str], *, pause: bool) -> dict:
        """Проверить весь выбор перед SSH. Сохранить только подтверждённые операции."""
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            await require_changes(tx, [sid], owner_id)
            configs = (
                await tx.session.scalars(
                    select(m.DeviceConfig).where(m.DeviceConfig.server_id == sid, m.DeviceConfig.id.in_(ids))
                )
            ).all()
            if not configs or len(configs) != len(set(ids)):
                raise NotFound(key="serverAccess.config_not_found")
            refs = []
            clients: dict[str, str] = {}
            for cfg in configs:
                if (
                    cfg.vpn_type not in PROVISIONED_VENDORS
                    or not cfg.client_id
                    or cfg.status not in {"paused", "active"}
                ):
                    raise BadRequest(key="serverAccess.pause_not_supported")
                refs.append((sid, cfg.proto or "", prov.material_from_config(cfg)))
                clients[cfg.id] = cfg.client_id
            if len(set(clients.values())) != len(clients):
                raise BadRequest(key="serverAccess.pause_not_supported")
            await ProvisioningService.require_not_busy(tx, sid, [cfg.proto or "" for cfg in configs])
        specs = [spec.id for cfg in configs if (spec := pc.spec_by_label(cfg.proto or ""))]
        applied = []
        new_status = "paused" if pause else "active"
        # a rebuild re-applies pauses from the database, so the status is saved before it may start
        with client_operation(sid, specs):
            done = await (prov.suspend_configs(refs) if pause else prov.resume_configs(refs))
            async with self.uow.transaction() as tx:
                await require_changes(tx, [sid], owner_id)
                owner = await tx.users.get(owner_id)
                admin = owner and await tx.admins.is_admin(owner_id)
                for obj in (
                    await tx.session.scalars(
                        select(m.DeviceConfig)
                        .where(m.DeviceConfig.server_id == sid, m.DeviceConfig.id.in_(ids))
                        .with_for_update()
                    )
                ).all():
                    if (
                        clients[obj.id] not in done
                        or obj.client_id != clients[obj.id]
                        or obj.status not in {"paused", "active"}
                    ):
                        continue
                    obj.status = new_status
                    applied.append(obj.id)
                    tx.audit.add_event(
                        at=time.time(),
                        actor_kind="admin" if admin else "user",
                        actor_id=owner_id,
                        actor_name=owner.name if owner else "",
                        type_=audit_types.ACCESS_REVOKE,
                        target_kind="server",
                        target_id=sid,
                        owner_user_id=owner_id,
                        meta_json=json.dumps({"action": "pause" if pause else "resume", "configId": obj.id}),
                    )
        failed = sorted(set(ids) - set(applied))
        return {"ok": not failed, "status": new_status, "applied": applied, "failed": failed}
