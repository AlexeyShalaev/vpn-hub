"""Серверы и VPN-ПО.

Мониторинг (статус/латентность): TCP-зонд по SSH-порту (см. infra.probe).
Provisioning VPN-ПО — реальный, по SSH (см. services.provisioning / infra.provisioning).
"""

from __future__ import annotations

import asyncio
import builtins
import json
import time
from collections.abc import Sequence
from dataclasses import replace
from typing import TYPE_CHECKING, Any, cast

import structlog
from sqlalchemy import delete as sa_delete
from sqlalchemy import select
from sqlalchemy import update as sa_update

from vpnhub.api.config import Settings
from vpnhub.common.catalog import DEFAULT_PORTS
from vpnhub.common.net import is_valid_host
from vpnhub.common.serializers import server_to_dict
from vpnhub.core import audit_types
from vpnhub.core.errors import BadRequest, DomainError, NotFound
from vpnhub.infra import metrics
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.probe import ProbeResult, probe_tcp
from vpnhub.infra.provisioning import awg_builds, awg_params, awg_profile, component_versions, reality, remediation
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.awg_params import AwgParams
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.base import ServerMaterial
from vpnhub.infra.provisioning.ssh import SshError
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import evidence, history, server_address
from vpnhub.services.client_gate import client_operation
from vpnhub.services.groups import bind_waiting_invites
from vpnhub.services.limits import effective_byte_limit, period_start, period_usage
from vpnhub.services.multihop import chain_operation, require_detached
from vpnhub.services.protection import Mode, require_allowed, require_changes, still_allowed
from vpnhub.services.provisioning import PROVISIONED_VENDORS, ProvisioningService

if TYPE_CHECKING:
    from vpnhub.services.telegram_proxy import TelegramProxyService

log = structlog.get_logger(__name__)

VPN_TYPES = ("amnezia", "openvpn", "outline", "hysteria2")


def _awg_build_choice(build_id: str, planned: tuple[str, ...], experimental: bool) -> dict[str, str]:
    """Owner's AmneziaWG build for a new install → {proto: build id}. Unverified builds need explicit opt-in."""
    build = awg_builds.get(build_id)
    if build is None:
        raise BadRequest(key="awg.unknown_build")
    if build.proto not in planned:
        raise BadRequest(key="awg.build_not_selected")
    if build.status == "unverified" and not experimental:
        raise BadRequest(key="awg.experimental_confirmation_required")
    return {build.proto: build.id}


def _parse_port(raw: str | None, default: int = 22) -> int:
    try:
        port = int(str(raw).strip())
    except ValueError:
        return default
    return port if 1 <= port <= 65535 else default


def _provider_metadata(raw: object) -> dict[str, Any]:
    if raw is None:
        return {}
    if not isinstance(raw, dict):
        raise BadRequest(key="server.provider_metadata_not_object")
    try:
        dumped = json.dumps(raw, ensure_ascii=False, allow_nan=False)
    except (TypeError, ValueError) as exc:
        raise BadRequest(key="server.provider_metadata_invalid_json") from exc
    if len(dumped) > 8192:
        raise BadRequest(key="server.provider_metadata_too_large")
    return cast("dict[str, Any]", json.loads(dumped))


def _apply_probe(s: m.Server, r: ProbeResult, at: float | None = None) -> None:
    if at is not None and s.last_check_at is not None and at <= s.last_check_at:
        return
    if not s.probe_evidence and s.last_check_at and s.status == "online":
        s.probe_evidence = {"tcp": {"lastSuccessAt": s.last_check_at}}
    s.latency_ms = r.latency_ms if r.ok else None
    s.last_check_at = at if at is not None else time.time()
    evidence.record_probe(s, r, s.last_check_at)
    # на плохом пути одна неудача ещё не значит, что сервер выключен
    s.status = "online" if r.ok or evidence.shaky(s, s.last_check_at) else "offline"


# Верхняя граница синхронной синхронизации при добавлении сервера: POST /servers ждёт синк,
# поэтому держим его ограниченным по времени, даже если сессия зависнет после подключения
# (keepalive в ssh.py — общая страховка; здесь — жёсткий потолок именно на путь создания).
POST_CREATE_SYNC_TIMEOUT = 30.0
SECOND_LOOK_AFTER = 5.0  # пауза перед повторной проверкой сервера, который до этого отвечал, сек


class ServerService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()  # realtime-сигналы (см. infra/events)

    def _secret(self, s: m.Server) -> str:
        return decrypt_secret(self.settings.secret_key, s.ssh_secret_encrypted) if s.ssh_secret_encrypted else ""

    async def list(self, owner_id: str) -> list[dict]:
        async with self.uow.query() as tx:
            servers = await tx.servers.for_owner(owner_id)
            runs = await evidence.client_runs(tx.session, owner_id, [s.id for s in servers])
            seen = await evidence.sightings(tx.session, [s.id for s in servers])
            return [self._with_evidence(s, runs.get(s.id, []), seen.get(s.id, [])) for s in servers]

    def _with_evidence(
        self, s: m.Server, client: Sequence[evidence.ClientRun], seen: Sequence[evidence.Sighting]
    ) -> dict:
        observed = evidence.observations(s, self.settings, client)
        installed = {p.proto for p in s.protocols if p.installed}
        return {
            **server_to_dict(s, self._secret(s)),
            "observations": observed,
            "reach": evidence.conclude(s, seen),
            "helped": evidence.helped([x for x in seen if x.protocol in installed]) if s.archived_at is None else {},
            "shaky": evidence.shaky(s) if s.archived_at is None else None,
            "outside": evidence.outside(s) if s.archived_at is None else None,
        }

    async def _evidence(self, tx: UowTransaction, s: m.Server) -> dict:
        runs = await evidence.client_runs(tx.session, s.owner_user_id, [s.id])
        seen = await evidence.sightings(tx.session, [s.id])
        return self._with_evidence(s, runs.get(s.id, []), seen.get(s.id, []))

    async def observation_history(self, owner_id: str, sid: str, period: history.Period, compare: str | None) -> dict:
        async with self.uow.query() as tx:
            days = await history.raw_retention_days(tx.session, self.settings)
        return await history.overview(self.uow, owner_id, sid, period, compare, retention_days=days)

    async def active_incidents(self, owner_id: str) -> dict:
        return await history.active_incidents(self.uow, owner_id)

    async def backup_candidates(self, owner_id: str, sid: str, period: history.Period) -> dict:
        return await history.backup_candidates(self.uow, owner_id, sid, period)

    async def set_preferred_backup(self, owner_id: str, sid: str, backup_id: str | None) -> dict:
        """Remember the owner's manual backup choice. Changes no client, config or route."""
        async with self.uow.transaction() as tx:
            server = await self._mutable(tx, owner_id, sid)
            if backup_id is not None:
                backup = await tx.servers.get(backup_id)
                if backup is None or backup.owner_user_id != owner_id:
                    raise NotFound(key="server.not_found")
                if backup.id == sid or backup.archived_at is not None:
                    raise BadRequest(key="server.backup_invalid")
            server.preferred_backup_id = backup_id
        self.bus.publish(TOPIC_SERVER, sid)
        return {"preferredBackupId": backup_id}

    async def update_network_notes(self, owner_id: str, sid: str, notes: history.NetworkNotes) -> dict:
        async with self.uow.transaction() as tx:
            server = await self._owned_live(tx, owner_id, sid)
            server.network_notes = notes.model_dump(mode="json", exclude_none=True, by_alias=True)
        self.bus.publish(TOPIC_SERVER, sid)
        return {"ok": True}

    async def begin_maintenance(self, owner_id: str, sid: str, minutes: int = 60) -> dict:
        """Mute history alerts for `minutes`. Repeating sets the end of the active window to now + minutes."""
        async with self.uow.transaction() as tx:
            await self._owned_live(tx, owner_id, sid)
            now = time.time()
            until = now + minutes * 60
            active = await self._active_windows(tx, owner_id, sid, now)
            if active:
                for window in active:
                    window.ends_at = until
            else:
                tx.session.add(
                    m.ServerMaintenanceWindow(server_id=sid, owner_user_id=owner_id, starts_at=now, ends_at=until)
                )
            self._note(tx, owner_id, sid, now, "maintenance")
        self.bus.publish(TOPIC_SERVER, sid)
        return {"until": until}

    async def end_maintenance(self, owner_id: str, sid: str) -> dict:
        """End the active maintenance window early. No-op when none is active."""
        async with self.uow.transaction() as tx:
            await self._owned_live(tx, owner_id, sid)
            now = time.time()
            active = await self._active_windows(tx, owner_id, sid, now)
            for window in active:
                window.ends_at = now
            if active:
                self._note(tx, owner_id, sid, now, "maintenanceEnd")
        if active:
            self.bus.publish(TOPIC_SERVER, sid)
        return {"until": None}

    @staticmethod
    async def _active_windows(
        tx: UowTransaction, owner_id: str, sid: str, now: float
    ) -> builtins.list[m.ServerMaintenanceWindow]:
        window = m.ServerMaintenanceWindow
        query = select(window).where(
            window.server_id == sid, window.owner_user_id == owner_id, window.starts_at <= now, window.ends_at > now
        )
        return list(await tx.session.scalars(query.with_for_update()))

    @staticmethod
    def _note(tx: UowTransaction, owner_id: str, sid: str, at: float, reason: str, protocol: str | None = None) -> None:
        history.record(
            tx,
            sid,
            stage="service",
            source="panel",
            protocol=protocol,
            transport=None,
            at=at,
            result="changed",
            reason=reason,
            owner_id=owner_id,
        )

    async def report_vpn(self, owner_id: str, sid: str, report: evidence.VpnReport) -> dict:
        async with self.uow.transaction() as tx:
            server = await self._owned_live(tx, owner_id, sid)
            if report.protocol not in pc.PROTOCOLS or not any(
                p.proto == report.protocol and p.installed for p in server.protocols
            ):
                raise BadRequest(key="server.protocol_not_installed")
            evidence.record_report(server, report)
            assert server.vpn_reports is not None
            at = server.vpn_reports[f"{report.network}/{report.protocol}"]["at"]
            history.record_snapshot(tx, server, evidence.observations(server, self.settings), at, report.network)
        self.bus.publish(TOPIC_SERVER, sid)
        return {"ok": True}

    async def _owned(self, tx: UowTransaction, owner_id: str, sid: str) -> m.Server:
        s: m.Server | None = await tx.servers.get(sid)
        if not s or s.owner_user_id != owner_id:
            raise NotFound(key="server.not_found")
        return s

    async def change_protection(self, owner_id: str, sid: str, mode: Mode, revision: int, confirmed: bool) -> dict:
        async with self.uow.transaction() as tx:
            server = await tx.session.scalar(
                select(m.Server).where(m.Server.id == sid, m.Server.owner_user_id == owner_id).with_for_update()
            )
            if not server:
                raise NotFound(key="server.not_found")
            if not confirmed or server.protection_revision != revision or mode not in ("normal", "locked", "isolated"):
                raise DomainError("POLICY_CHANGED", http_status=409, key="server.policy_changed")
            lifted = mode == "normal" and server.protection_mode != "normal"
            if mode != server.protection_mode:
                previous = server.protection_mode
                server.protection_mode = mode
                server.protection_revision += 1
                if mode != "normal":
                    for protocol in server.protocols:
                        if protocol.state == "installing":
                            protocol.state = "error"
                            protocol.error_code = "SERVER_PROTECTED"
                await self._audit(tx, owner_id, audit_types.SERVER_PROTECTION, server, previous)
            result = server_to_dict(server, self._secret(server))
        if lifted:
            # приглашения, отложенные защитой, привязываются сразу, без повторного входа участника
            async with self.uow.transaction() as tx:
                await bind_waiting_invites(tx, owner_id)
        self.bus.publish(TOPIC_SERVER)
        return result

    def _telegram(self) -> TelegramProxyService:
        from vpnhub.services.telegram_proxy import TelegramProxyService  # noqa: PLC0415 — цикл импорта

        return TelegramProxyService(self.uow, self.settings, self.bus)

    async def _mutable(self, tx: UowTransaction, owner_id: str, sid: str) -> m.Server:
        await require_changes(tx, [sid], owner_id)
        return await self._owned(tx, owner_id, sid)

    async def _owned_live(self, tx: UowTransaction, owner_id: str, sid: str) -> m.Server:
        """Свой и НЕ архивный сервер: для операций, которым нужен живой хост (SSH, зонд, установка)."""
        s = await self._mutable(tx, owner_id, sid)
        if s.archived_at is not None:
            raise BadRequest(key="server.archived")
        if (s.system_update or {}).get("phase") in ("updating", "restarting", "checking"):
            raise BadRequest(key="server.system_updating")
        return s

    async def get(self, owner_id: str, sid: str) -> dict:
        async with self.uow.query() as tx:
            s = await self._owned(tx, owner_id, sid)
            return await self._evidence(tx, s)

    async def create(self, owner_id: str, data: dict) -> dict:
        name = (data.get("name") or "").strip()
        ip = (data.get("ip") or "").strip()
        location = (data.get("location") or "").strip()
        if not name or not ip or not location:
            raise BadRequest(key="server.required_fields_missing")
        if not is_valid_host(ip):
            raise BadRequest(key="server.invalid_host")
        async with self.uow.transaction() as tx:
            s = m.Server(
                owner_user_id=owner_id,
                name=name,
                provider=data.get("provider") or "Другой",
                ip=ip,
                ssh_user=data.get("sshUser") or "root",
                ssh_port=str(data.get("sshPort") or "22"),
                ssh_auth=data.get("auth") or "key",
                ssh_secret_encrypted=encrypt_secret(self.settings.secret_key, data.get("secret") or ""),
                location=location,
                provider_metadata=_provider_metadata(data.get("providerMetadata")),
                status="unknown",
            )
            tx.servers.add(s)
            await tx.session.flush()
            for t in VPN_TYPES:
                tx.session.add(m.ServerVpn(server_id=s.id, type=t, port=DEFAULT_PORTS[t]))
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def update(self, owner_id: str, sid: str, data: dict) -> dict:
        if data.get("ip") is not None:
            ip = str(data["ip"]).strip()
            if not is_valid_host(ip):
                raise BadRequest(key="server.invalid_host")
            data = {**data, "ip": ip}  # хранить обрезанное значение (валидатор строг к пробелам)
        if data.get("location") is not None:
            location = str(data["location"]).strip()
            if not location:
                raise BadRequest(key="server.location_required")
            data = {**data, "location": location}  # хранить обрезанное значение
        async with chain_operation(sid), self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            previous_endpoint = s.ip, s.ssh_port
            if data.get("ip") is not None and data["ip"] != s.ip:
                await require_detached(tx, sid)
                # typed by hand, without a look at the machine there: its key is not known yet
                await server_address.move(tx, s, data["ip"], time.time())
                s.ssh_host_key = None
            for field, key in [
                ("name", "name"),
                ("provider", "provider"),
                ("ssh_user", "sshUser"),
                ("ssh_port", "sshPort"),
                ("ssh_auth", "auth"),
                ("location", "location"),
            ]:
                if key in data and data[key] is not None:
                    setattr(s, field, str(data[key]))
            if (s.ip, s.ssh_port) != previous_endpoint:
                evidence.reset_evidence(s)
                s.network_notes = None
                history.record(
                    tx,
                    sid,
                    stage="service",
                    source="panel",
                    protocol=None,
                    transport=None,
                    at=time.time(),
                    result="changed",
                    reason="endpoint",
                    owner_id=owner_id,
                )
            if "providerMetadata" in data:
                s.provider_metadata = _provider_metadata(data.get("providerMetadata"))
            if data.get("secret"):
                s.ssh_secret_encrypted = encrypt_secret(self.settings.secret_key, data["secret"])
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def migrate(self, owner_id: str, sid: str, data: dict) -> dict:
        """Миграция сервера на новый VPS (старый недоступен/заблокирован).

        Сценарий: у сервера меняются SSH-реквизиты (новый IP/порт/юзер/секрет), затем все
        установленные provisioned-протоколы переустанавливаются на новом хосте существующими
        install-путями (фоново, прогресс — через state=installing, как обычная установка).

        ЧЕСТНОСТЬ (матрица — tasks/07-server-migration.md): material_encrypted хранит только
        ПУБЛИЧНЫЙ материал (pubkey/psk/CA cert/apiUrl/cert-pin) — приватная identity сервера
        (awg-приватник, Reality privateKey, CA-ключ, состояние shadowbox) генерится внутри
        контейнера при install и НЕ персистится, поэтому ни один вендор сегодня не умеет
        переустановку «с тем же материалом»: переустановка даёт новую identity. Плюс endpoint
        клиентских конфигов содержит IP старого сервера — при смене IP их пришлось бы
        перескачивать в любом случае. Поэтому все выданные конфиги честно помечаются
        revoked → участник переиздаёт конфиг в один клик (существующий flow: revoked
        переиздаётся заново, уже с новым адресом). Ledger отзыва (pending_revoke_json)
        обнуляется — долг относился к контейнерам старого хоста, которых больше нет.
        """
        ip = str(data.get("ip") or "").strip()
        if not ip:
            raise BadRequest(key="server.new_ip_required")
        if not is_valid_host(ip):
            raise BadRequest(key="server.invalid_host")

        prov = ProvisioningService(self.uow, self.settings)
        async with chain_operation(sid), self.uow.transaction() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            await require_detached(tx, sid)
            await server_address.move(tx, s, ip, time.time())
            s.previous_ip = s.ssh_host_key = None  # another machine
            if data.get("sshUser"):
                s.ssh_user = str(data["sshUser"])
            if data.get("sshPort"):
                s.ssh_port = str(data["sshPort"])
            if data.get("auth"):
                s.ssh_auth = str(data["auth"])
            if data.get("secret"):  # пусто → оставить текущий секрет (тот же ключ подходит к новому VPS)
                s.ssh_secret_encrypted = encrypt_secret(self.settings.secret_key, data["secret"])
            evidence.reset_evidence(s)
            s.network_notes = None
            history.record(
                tx,
                sid,
                stage="service",
                source="panel",
                protocol=None,
                transport=None,
                at=time.time(),
                result="changed",
                reason="endpoint",
                owner_id=owner_id,
            )

            # что переустанавливаем на новом хосте: все установленные provisioned-протоколы
            reinstall: dict[str, builtins.list[str]] = {}
            for p in s.protocols:
                if p.vendor in PROVISIONED_VENDORS and p.installed:
                    reinstall.setdefault(p.vendor, []).append(p.proto)
                p.pending_revoke_json = None  # долг отзыва — про контейнеры старого хоста

            # выданные конфиги: клиентов на новом хосте нет → помечаем revoked (требуют перевыдачи)
            marked = await tx.session.execute(
                sa_update(m.DeviceConfig)
                .where(m.DeviceConfig.server_id == sid, m.DeviceConfig.status == "active")
                .values(status="revoked")
            )
            for vendor, proto_ids in reinstall.items():
                await prov.mark_installing(tx, sid, vendor, proto_ids)
            telegram_port = await self._telegram().move(tx, sid)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))

        for vendor, proto_ids in reinstall.items():
            prov.schedule_install(
                sid, vendor, proto_ids, revision=s.protection_revision
            )  # долгая переустановка — в фоне
        if telegram_port is not None:  # ссылки людей сохраняют секреты: меняется только адрес
            self._telegram().schedule(sid, telegram_port)
        log.info("server_migration_started", server_id=sid, reinstall=reinstall)
        return {
            "server": result,
            "reinstall": reinstall,  # вендор → протоколы, переустанавливаемые на новом хосте
            # конфигов помечено к перевыдаче (rowcount типизирован только у CursorResult)
            "configsRevoked": int(marked.rowcount or 0),  # type: ignore[attr-defined]
        }

    async def delete(self, owner_id: str, sid: str) -> None:
        async with chain_operation(sid):
            prov = ProvisioningService(self.uow, self.settings)
            async with self.uow.query() as tx:
                s = await self._mutable(tx, owner_id, sid)
                await require_detached(tx, sid)
                # архивный сервер выключен: контейнеры не сносим (SSH некуда), просто забываем его
                vendors = (
                    set()
                    if s.archived_at is not None
                    else {p.vendor for p in s.protocols if p.installed and p.vendor in PROVISIONED_VENDORS}
                )
                server = s
                telegram = s.archived_at is None and await tx.session.get(m.TelegramProxy, sid) is not None
            for vendor in vendors:
                await prov.remove_vendor(server, vendor)  # снести контейнеры (пиры уйдут вместе с ними), best-effort
            if telegram:
                await self._telegram().clear(server)
            async with self.uow.transaction() as tx:
                s = await self._mutable(tx, owner_id, sid)
                await require_detached(tx, sid)
                await tx.session.execute(sa_delete(m.DeviceConfig).where(m.DeviceConfig.server_id == sid))
                await tx.session.delete(s)

    # ---- архив ----
    # Архив = сервер выключен и больше не используется, но история (трафик, метрики, финансы,
    # аудит) нужна. Ничего не делаем по SSH: хост, скорее всего, уже недоступен. Строки доступа
    # (пулы, группы) и выданные конфиги сохраняются, так что возврат из архива всё восстанавливает.

    async def archive(self, owner_id: str, sid: str) -> dict:
        async with chain_operation(sid), self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            if s.archived_at is None:  # повторный вызов — no-op (без второго события)
                # мультихоп: архив выхода/входа молча сломал бы цепочку у живого сервера — пусть
                # владелец сначала явно удалит цепочку (это SSH-операция, её надо сделать до архива)
                if await tx.servers.in_chains(sid):
                    raise BadRequest(key="server.archive_in_chain")
                now = time.time()
                s.archived_at = now
                # финансы: закрыть текущий сегмент цены — расход дальше не начисляется, история остаётся
                await tx.session.execute(
                    sa_update(m.ServerPrice)
                    .where(m.ServerPrice.server_id == sid, m.ServerPrice.effective_to.is_(None))
                    .values(effective_to=now)
                )
                await self._audit(tx, owner_id, audit_types.SERVER_ARCHIVE, s)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))
        self.bus.publish(TOPIC_SERVER, sid)
        return result

    async def unarchive(self, owner_id: str, sid: str) -> dict:
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            archived_at = s.archived_at
            if archived_at is not None:
                now = time.time()
                s.archived_at = None
                s.status, s.latency_ms, s.last_check_at = "unknown", None, None
                s.probe_evidence = None
                # финансы: если архив закрыл сегмент цены — продолжаем ту же цену с этого момента
                last = (
                    (
                        await tx.session.execute(
                            select(m.ServerPrice)
                            .where(m.ServerPrice.server_id == sid, m.ServerPrice.effective_to.is_not(None))
                            .order_by(m.ServerPrice.effective_from.desc())
                        )
                    )
                    .scalars()
                    .first()
                )
                if last is not None and last.effective_to is not None and abs(last.effective_to - archived_at) < 1:
                    tx.session.add(
                        m.ServerPrice(
                            server_id=sid,
                            amount_micros=last.amount_micros,
                            currency=last.currency,
                            period=last.period,
                            anchor_day=last.anchor_day,
                            effective_from=now,
                            effective_to=None,
                        )
                    )
                await self._audit(tx, owner_id, audit_types.SERVER_UNARCHIVE, s)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))
            # чьи конфиги лежат на сервере — их доступ могли сузить, пока сервер был в архиве
            user_ids = (
                list(
                    (
                        await tx.session.execute(
                            select(m.Device.user_id)
                            .join(m.DeviceConfig, m.DeviceConfig.device_id == m.Device.id)
                            .where(m.DeviceConfig.server_id == sid)
                            .distinct()
                        )
                    )
                    .scalars()
                    .all()
                )
                if archived_at is not None
                else []
            )
        if user_ids:
            try:
                await ProvisioningService(self.uow, self.settings).reconcile_users(
                    user_ids, owner_id=owner_id, server_ids=[sid]
                )
            except Exception as e:  # best-effort: хост может ещё не подняться, сверка повторится позже
                log.warning("unarchive_reconcile_failed", server_id=sid, error=str(e))
        self.bus.publish(TOPIC_SERVER, sid)
        return result

    @staticmethod
    async def _audit(tx: UowTransaction, owner_id: str, type_: str, s: m.Server, previous: str | None = None) -> None:
        owner = await tx.users.get(owner_id)
        tx.audit.add_event(
            at=time.time(),
            actor_kind="admin" if owner and await tx.admins.is_admin(owner_id) else "user",
            actor_id=owner_id,
            actor_name=owner.name if owner else "",
            type_=type_,
            target_kind="server",
            target_id=s.id,
            owner_user_id=owner_id,
            meta_json=json.dumps(
                {"server": s.name}
                if previous is None
                else {"from": previous, "to": s.protection_mode, "revision": s.protection_revision},
                ensure_ascii=False,
            ),
        )

    async def check(self, owner_id: str, sid: str) -> dict:
        """Проверить один сервер по запросу (TCP-зонд по SSH-порту)."""
        async with self.uow.transaction() as tx:
            s = await tx.session.scalar(
                select(m.Server).where(m.Server.id == sid, m.Server.owner_user_id == owner_id).with_for_update()
            )
            if s is None:
                raise NotFound(key="server.not_found")
            if s.archived_at is not None:
                raise BadRequest(key="server.archived")
            require_allowed(s.protection_mode, tcp=True)
            result = await probe_tcp(s.ip, _parse_port(s.ssh_port), self.settings.monitor_timeout)
            _apply_probe(s, result)
            assert s.last_check_at is not None
            history.record_snapshot(tx, s, evidence.observations(s, self.settings), s.last_check_at, "panel")
            await tx.session.flush()
            await tx.session.refresh(s)
            return await self._evidence(tx, s)

    async def sync(self, owner_id: str, sid: str) -> dict:
        """Сверить реальное состояние сервера (контейнеры/клиенты) с нашей БД по запросу."""
        from vpnhub.services.sync import SyncService  # noqa: PLC0415 — избегаем цикла import

        async with self.uow.query() as tx:
            await self._owned_live(tx, owner_id, sid)
        syncer = SyncService(self.uow, self.settings)
        outcome = await syncer.sync_server(sid)
        if outcome.get("reachable"):
            await syncer.read_system(sid, packages=False)  # looking for updates is slow: the background tick does it
            await syncer.refresh_telegram(sid)
        async with self.uow.query() as tx:
            s = await self._owned(tx, owner_id, sid)
            return {
                **(await self._evidence(tx, s)),
                "syncSucceeded": bool(outcome.get("reachable") and not outcome.get("error")),
            }

    async def check_and_sync(self, owner_id: str, sid: str) -> None:
        """Сразу после добавления сервера: пинг, и если онлайн — синхронизация состояния.

        Best-effort: сбой проверки/синка не должен ничего ломать (сервер может быть офлайн
        или недоступен по SSH) — просто логируем.
        """
        try:
            res = await self.check(owner_id, sid)
        except Exception as e:
            log.warning("post_create_check_failed", server_id=sid, error=str(e))
            return
        if res.get("status") != "online":
            return
        try:
            async with asyncio.timeout(POST_CREATE_SYNC_TIMEOUT):
                await self.sync(owner_id, sid)
        except Exception as e:  # включая TimeoutError — синк best-effort, создание сервера не ломаем
            log.warning("post_create_sync_failed", server_id=sid, error=str(e))

    async def run_tick(self) -> int:
        """Фоновая проверка всех серверов (вызывается планировщиком и на старте).

        Зонды выполняются вне транзакции и конкурентно (с ограничением семафором),
        затем результаты пишутся одной короткой транзакцией — чтобы не держать
        соединение к БД открытым на время сетевых таймаутов.
        """
        async with self.uow.query() as tx:
            watched = [s for s in await tx.servers.active() if s.protection_mode in ("normal", "locked")]
            targets = [(s.id, s.ip, _parse_port(s.ssh_port), s.protection_revision) for s in watched]
            seen_online = {s.id for s in watched if s.status == "online"}
        if not targets:
            return 0

        timeout = self.settings.monitor_timeout
        sem = asyncio.Semaphore(max(1, self.settings.monitor_concurrency))

        observed: dict[str, float] = {}

        async def run_one(sid: str, host: str, port: int, rev: int) -> tuple[str, ProbeResult] | None:
            async with sem:
                if not await still_allowed(self.uow, sid, rev, tcp=True):
                    return None
                try:
                    result = await probe_tcp(host, port, timeout)
                    if result.ok or result.reason != "timeout" or sid not in seen_online:
                        return sid, result
                    # только что отвечал: прежде чем пугать владельца, спросим ещё раз чуть позже
                    await asyncio.sleep(SECOND_LOOK_AFTER)
                    if not await still_allowed(self.uow, sid, rev, tcp=True):
                        return None
                    again = await probe_tcp(host, port, timeout)
                    return sid, replace(again, lost=again.lost + 1)
                except Exception as e:  # одна сбойная проверка не должна ронять весь тик
                    log.warning("server_probe_failed", server_id=sid, error=str(e))
                    return sid, ProbeResult(False, None, "ошибка зонда")
                finally:
                    observed[sid] = time.time()

        reports = await asyncio.gather(*(run_one(*target) for target in targets))
        results = [r for r in reports if r is not None]

        changed = False
        endpoints = {sid: (host, port, revision) for sid, host, port, revision in targets}
        async with self.uow.transaction() as tx:
            current = await tx.session.scalars(
                select(m.Server)
                .where(m.Server.id.in_(endpoints.keys()), m.Server.archived_at.is_(None))
                .order_by(m.Server.id)
                .with_for_update()
            )
            by_id = {s.id: s for s in current}
            accepted = []
            for sid, result in results:
                s = by_id.get(sid)
                if (
                    s is None
                    or s.protection_mode == "isolated"
                    or (s.ip, _parse_port(s.ssh_port), s.protection_revision) != endpoints[sid]
                ):
                    continue
                prev = s.status, evidence.shaky(s) is not None
                _apply_probe(s, result, observed[sid])
                if s.last_check_at == observed[sid]:
                    history.record_snapshot(tx, s, evidence.observations(s, self.settings), observed[sid], "panel")
                    accepted.append((sid, result))
                if (s.status, evidence.shaky(s) is not None) != prev:
                    changed = True
            results = accepted
            await tx.session.flush()

        if changed:  # пуш только при смене статуса — не спамим шину каждый тик
            self.bus.publish(TOPIC_SERVER)

        online = sum(1 for _, r in results if r.ok)
        await self._update_metrics()  # прикладные гейджи для admin-дашборда (best-effort)
        online_ids = [sid for sid, r in results if r.ok]
        await self._collect_host_metrics(online_ids)  # per-server ресурсы (best-effort, не влияет на статус)
        log.info("server_monitor_tick", total=len(results), online=online, offline=len(results) - online)
        return len(results)

    async def _collect_host_metrics(self, online_ids: builtins.list[str]) -> None:
        """Собрать ресурсы хоста (CPU/RAM/диск/…) с онлайн-серверов отдельными SSH-сессиями.

        Строго best-effort: гоняется ПОСЛЕ записи статусов, каждый сервер изолирован (сбой одного не
        трогает остальных), общий сбой глотается — мониторинг online/offline от этого не зависит.
        """
        if not online_ids:
            return
        try:
            from vpnhub.services.hostmetrics import HostMetricsService  # noqa: PLC0415 — избегаем цикла import

            svc = HostMetricsService(self.uow, self.settings)
            async with self.uow.query() as tx:
                servers = [
                    s
                    for sid in online_ids
                    if (s := await tx.servers.get(sid)) is not None and s.protection_mode == "normal"
                ]

            sem = asyncio.Semaphore(max(1, self.settings.monitor_concurrency))

            async def one(server: m.Server) -> None:
                async with sem:
                    try:
                        await svc.collect_for(server)
                    except Exception as e:  # изоляция: один сервер не роняет сбор остальных
                        log.warning("host_metrics_collect_failed", server_id=server.id, error=str(e))

            await asyncio.gather(*(one(s) for s in servers))
        except Exception:
            log.warning("host_metrics_tick_failed", exc_info=True)

    async def _update_metrics(self) -> None:
        """Обновить прикладные гейджи (серверы по статусу/latency, ошибки provisioning).

        Best-effort: сбой метрик не должен ронять мониторинг-тик.
        """
        try:
            async with self.uow.query() as tx:
                servers = await tx.servers.active()  # архивные не считаются ни online, ни offline
                protocols = list(
                    (await tx.session.execute(select(m.ServerProtocol).where(m.ServerProtocol.state == "error")))
                    .scalars()
                    .all()
                )
            counts: dict[str, int] = {"online": 0, "offline": 0, "unknown": 0}
            latencies: list[int] = []
            for s in servers:
                counts[s.status] = counts.get(s.status, 0) + 1
                if s.status == "online" and s.latency_ms is not None:
                    latencies.append(s.latency_ms)
            avg = sum(latencies) / len(latencies) if latencies else None
            by_code: dict[str, int] = {}
            for p in protocols:
                code = p.error_code or "unknown"
                by_code[code] = by_code.get(code, 0) + 1
            metrics.set_server_gauges(counts, avg)
            metrics.set_provisioning_errors(by_code)
        except Exception:
            log.warning("server_metrics_update_failed", exc_info=True)

    async def vpn_op(
        self,
        owner_id: str,
        sid: str,
        vtype: str,
        op: str,
        protos: builtins.list[str] | None = None,
        *,
        awg_build: str | None = None,
        experimental: bool = False,
    ) -> dict:
        async with chain_operation(sid):
            if vtype not in VPN_TYPES:
                raise BadRequest(key="server.unknown_vpn_type")
            builds: dict[str, str] | None = None
            if awg_build and op == "install":
                planned = ProvisioningService.resolve_proto_ids(vtype, protos) if vtype == pc.VENDOR_AMNEZIA else ()
                builds = _awg_build_choice(awg_build, planned, experimental)
            if op in ("fix", "install", "remove") and vtype == pc.VENDOR_AMNEZIA:
                planned = ProvisioningService.resolve_proto_ids(vtype, protos if op == "install" else None)
                if any(pc.spec_by_id(pid).kind == "xray" for pid in planned):
                    async with self.uow.query() as tx:
                        await self._owned_live(tx, owner_id, sid)
                        await require_detached(tx, sid)
            if op == "fix":
                return await self.apply_fix(owner_id, sid, vtype)
            if op not in ("install", "remove", "start", "stop"):
                raise BadRequest(key="server.unknown_operation")
            # все вендоры (amnezia/openvpn/outline/hysteria2) — реальный provisioning
            return await self._provisioned_op(owner_id, sid, vtype, op, protos, builds)

    async def apply_fix(self, owner_id: str, sid: str, vtype: str) -> dict:
        """Автофикс ошибки установки вендора: устранить причину по SSH и переустановить.

        Работает только для kind="auto"-ошибок (см. remediation): подбираем подсказку по
        error_code/error первого сбойного протокола вендора, гоняем идемпотентный фикс-скрипт
        (если есть), затем запускаем обычную фоновую переустановку только сбойных протоколов.
        """
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            broken = [p for p in s.protocols if p.vendor == vtype and p.state == "error"]
            if not broken:
                raise BadRequest(key="server.no_error_to_fix")
            errored = broken[0]
            # a reinstall creates new server keys, so the vendor's working protocols must stay untouched
            proto_ids = [p.proto for p in broken]
            rem = remediation.resolve(errored.error_code, errored.error)
            if rem is None or rem.kind != "auto" or rem.fix_id is None:
                raise BadRequest(key="server.fix_not_automatic")
            fix_id = rem.fix_id
        # SSH-фикс — вне транзакции (может занять время)
        try:
            await prov.run_fix(s, fix_id)
        except (SshError, ProvisioningError) as e:
            raise BadRequest(key="server.fix_failed", params={"error": str(e)}) from e
        # авто-переустановка сбойных протоколов (как install): помечаем installing и уходим в фон
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            await prov.mark_installing(tx, sid, vtype, proto_ids)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))
        prov.schedule_install(sid, vtype, proto_ids, revision=s.protection_revision)
        return result

    async def _provisioned_op(
        self,
        owner_id: str,
        sid: str,
        vendor: str,
        op: str,
        protos: builtins.list[str] | None = None,
        builds: dict[str, str] | None = None,
    ) -> dict:
        """Реальный provisioning вендора: install(фон, выбранные протоколы)/remove/start/stop."""
        prov = ProvisioningService(self.uow, self.settings)

        if op == "install":
            # выбранное подмножество протоколов вендора (пусто/None → все); докачка = install части
            proto_ids = ProvisioningService.resolve_proto_ids(vendor, protos)
            if not proto_ids:
                raise BadRequest(key="server.no_protocols_selected")
            async with self.uow.transaction() as tx:
                s = await self._owned_live(tx, owner_id, sid)
                vpn = next((v for v in s.vpns if v.type == vendor), None)
                if vpn is None:
                    vpn = m.ServerVpn(server_id=sid, type=vendor, port=DEFAULT_PORTS[vendor])
                    tx.session.add(vpn)
                await prov.mark_installing(tx, sid, vendor, proto_ids)
                await tx.session.flush()
                await tx.session.refresh(s)
                result = server_to_dict(s, self._secret(s))
            # долгая установка — в фоне
            prov.schedule_install(sid, vendor, proto_ids, revision=s.protection_revision, builds=builds)
            return result

        if op == "remove":
            async with self.uow.query() as tx:
                s = await self._owned_live(tx, owner_id, sid)
            await prov.remove_vendor(s, vendor)
            async with self.uow.transaction() as tx:
                s = await self._mutable(tx, owner_id, sid)
                for sp in s.protocols:
                    if sp.vendor == vendor:
                        sp.state, sp.installed, sp.running = "absent", False, False
                vpn = next((v for v in s.vpns if v.type == vendor), None)
                if vpn:
                    vpn.installed = vpn.running = False
                # снять доступ групп и удалить выданные конфиги (контейнеры снесены — пиров нет)
                await tx.session.execute(
                    sa_delete(m.GroupServerAccess).where(
                        m.GroupServerAccess.server_id == sid, m.GroupServerAccess.vpn_type == vendor
                    )
                )
                await tx.session.execute(
                    sa_delete(m.DeviceConfig).where(m.DeviceConfig.server_id == sid, m.DeviceConfig.vpn_type == vendor)
                )
                await tx.session.flush()
                await tx.session.refresh(s)
                return server_to_dict(s, self._secret(s))

        # start / stop
        async with self.uow.query() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            if s.status != "online":
                raise BadRequest(key="server.must_be_online")
        try:
            await prov.lifecycle_vendor(s, vendor, op)
        except (SshError, ProvisioningError) as e:
            raise BadRequest(key="server.operation_failed", params={"error": str(e)}) from e
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            history.record(
                tx,
                sid,
                stage="service",
                source="panel",
                protocol=vendor,
                transport=None,
                at=time.time(),
                result="changed",
                reason=op,
                owner_id=owner_id,
            )
            running = op == "start"
            for sp in s.protocols:
                if sp.vendor == vendor and sp.installed:
                    sp.running = running
            vpn = next((v for v in s.vpns if v.type == vendor), None)
            if vpn:
                vpn.running = running
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def protocol_op(
        self, owner_id: str, sid: str, proto_id: str, op: str, body: dict[str, Any] | None = None
    ) -> dict:
        """Операция над ОДНИМ протоколом: remove (снос+отзыв) / start / stop (свитчер контейнера)."""
        if proto_id not in pc.PROTOCOLS:
            raise BadRequest(key="server.unknown_protocol")
        if op == "remove":
            return await self.remove_protocol(owner_id, sid, proto_id)
        if op == "update":
            body = body or {}
            return await self.update_protocol(
                owner_id,
                sid,
                proto_id,
                awg_build=body.get("awgBuild") if isinstance(body.get("awgBuild"), str) else None,
                confirmed=body.get("confirmed") is True,
                experimental=body.get("experimental") is True,
            )
        if op not in ("start", "stop"):
            raise BadRequest(key="server.unknown_operation")
        return await self._lifecycle_protocol(owner_id, sid, proto_id, op)

    async def update_protocol(
        self,
        owner_id: str,
        sid: str,
        proto_id: str,
        *,
        awg_build: str | None = None,
        confirmed: bool = False,
        experimental: bool = False,
    ) -> dict:
        """Обновить серверный компонент протокола до эталонной версии релиза панели.

        AmneziaWG: пересборка на другую сборку того же профиля из манифеста (awg_builds) после
        предпросмотра и явного подтверждения; ключи, пиры и параметры сохраняются (см. _update_awg).

        Hysteria2: новая версия на место старой, ключи людей и сертификат сохраняются (schedule_rebuild).

        Остальные (Xray). Идемпотентная пересборка контейнера: install гоняет `docker build --no-cache --pull`,
        то есть тянет свежий образ/бинарник и пересоздаёт контейнер. Разрешаем только когда
        детект реально видит доступное обновление (иначе — no-op, не трогаем рабочий контейнер).

        ВАЖНО (см. tasks/04): пересоздание контейнера теряет заведённых внутри клиентов —
        их переустановку после rebuild выполняет фоновый sync-дренаж/reconcile не полностью.
        Полное сохранение клиентов при обновлении ведётся отдельно (registry/recreate) и
        размечено как remaining; здесь — безопасный скелет пересборки под явным флагом обновления.
        """
        if proto_id not in pc.PROTOCOLS:
            raise BadRequest(key="server.unknown_protocol")
        spec = pc.spec_by_id(proto_id)
        if spec.kind == "wireguard":
            return await self._update_awg(owner_id, sid, proto_id, awg_build, confirmed, experimental)
        prov = ProvisioningService(self.uow, self.settings)
        async with chain_operation(sid), self.uow.transaction() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            if spec.kind == "xray":
                await require_detached(tx, sid)
            if s.status != "online":
                raise BadRequest(key="server.must_be_online")
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if not sp or not sp.installed:
                raise BadRequest(key="server.protocol_not_installed")
            if not component_versions.update_available(proto_id, sp.image_version):
                raise BadRequest(key="server.update_not_available")
            if spec.kind == "hysteria2":
                if not sp.running or not sp.material_encrypted:  # the keys are read from the running container
                    raise BadRequest(key="server.protocol_not_installed_or_stopped")
                if sp.state == "installing":
                    raise BadRequest(key="awg.update_in_progress")
                sp.state, sp.error, sp.error_code = "installing", None, None  # the old one works until the swap
            else:
                await prov.mark_installing(tx, sid, spec.vendor, (proto_id,))
            # the rebuild recreates the container: every connection to this protocol restarts
            self._note(tx, owner_id, sid, time.time(), "rebuild", proto_id)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))
        if spec.kind == "hysteria2":
            prov.schedule_rebuild(sid, proto_id, revision=s.protection_revision)
        else:
            prov.schedule_install(
                sid, spec.vendor, (proto_id,), revision=s.protection_revision
            )  # rebuild --no-cache --pull → фон
        return result

    async def _update_awg(
        self, owner_id: str, sid: str, proto_id: str, build_id: str | None, confirmed: bool, experimental: bool
    ) -> dict:
        """Same-profile AmneziaWG build update. Same lock, protection and online checks as other updates."""
        prov = ProvisioningService(self.uow, self.settings)
        async with chain_operation(sid), self.uow.transaction() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            if s.status != "online":
                raise BadRequest(key="server.must_be_online")
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if not sp or not sp.installed or not sp.running:
                raise BadRequest(key="server.protocol_not_installed_or_stopped")
            if sp.state == "installing":
                raise BadRequest(key="awg.update_in_progress")
            preview = awg_profile.update_preview(
                proto_id,
                json.loads(sp.params_json) if sp.params_json else None,
                build_id=sp.build_id,
                build_image=sp.build_image,
                observed_image=sp.observed_image,
                new_fields_detected=sp.error_code == "awg_unsupported",
                target_id=build_id,
                peers=0,
            )
            if preview["blocked"]:
                raise BadRequest(key=preview["blocked"])
            if not confirmed:
                raise BadRequest(key="awg.update_confirm_required")
            if preview["requiresExperimental"] and not experimental:
                raise BadRequest(key="awg.experimental_confirmation_required")
            sp.state, sp.error, sp.error_code = "installing", None, None
            # the rebuild replaces the container: every connection to this protocol restarts
            self._note(tx, owner_id, sid, time.time(), "rebuild", proto_id)
            await tx.session.flush()
            await tx.session.refresh(s)
            result = server_to_dict(s, self._secret(s))
        prov.schedule_rebuild(sid, proto_id, str(build_id), revision=s.protection_revision)
        return result

    async def _lifecycle_protocol(self, owner_id: str, sid: str, proto_id: str, op: str) -> dict:
        """Временно остановить/снова запустить контейнер одного протокола (docker start/stop)."""
        spec = pc.spec_by_id(proto_id)
        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            if s.status != "online":
                raise BadRequest(key="server.must_be_online")
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if not sp or not sp.installed:
                raise BadRequest(key="server.protocol_not_installed")
        try:
            await prov.lifecycle_protocol(s, proto_id, op)
        except (SshError, ProvisioningError) as e:
            raise BadRequest(key="server.operation_failed", params={"error": str(e)}) from e
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if sp is not None:
                sp.running = op == "start"
                history.record(
                    tx,
                    sid,
                    stage="service",
                    source="panel",
                    protocol=proto_id,
                    transport=None,
                    at=time.time(),
                    result="changed",
                    reason=op,
                    owner_id=owner_id,
                )
            await ProvisioningService._refresh_vendor_flags(tx, sid, spec.vendor)
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def set_protocol_params(
        self,
        owner_id: str,
        sid: str,
        proto_id: str,
        preset: str | None = None,
        values: dict[str, str] | None = None,
    ) -> dict:
        """Сменить obfuscation-параметры AmneziaWG: переписать живой awg0.conf по SSH + записать params_json.

        Порядок важен: сначала SSH-применение, затем запись в БД — при SSH-ошибке params_json не меняется
        (иначе рассинхрон сторон и все клиенты отвалятся). Пиры сохраняются (syncconf).
        """
        if proto_id not in pc.PROTOCOLS:
            raise BadRequest(key="server.unknown_protocol")
        spec = pc.spec_by_id(proto_id)
        if spec.kind != "wireguard":
            raise BadRequest(key="server.obfuscation_amneziawg_only")

        prov = ProvisioningService(self.uow, self.settings)
        async with self.uow.query() as tx:
            s = await self._owned_live(tx, owner_id, sid)
            if s.status != "online":
                raise BadRequest(key="server.must_be_online")
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if not sp or not sp.installed or not sp.running:
                raise BadRequest(key="server.protocol_not_installed_or_stopped")
            if sp.state == "installing":  # a rebuild restores the old config over this change
                raise BadRequest(key="server.protocol_busy")

            current = AwgParams.from_dict(json.loads(sp.params_json)) if sp.params_json else None
            if current is None:
                raise BadRequest(key="server.no_current_obfuscation_params")

            if preset == "default":
                fresh = AwgProvisioner.new_params(spec.is_awg2)
                # сохранить subnet/i-junk текущего сервера, обновить только obfuscation-поля
                target = awg_params.merge_editable(current, fresh.as_dict())
            elif preset in ("aggressive", "mobile"):
                target = awg_params.merge_editable(current, awg_params.PRESETS[preset])
            elif values:
                target = awg_params.merge_editable(current, values)
            else:
                raise BadRequest(key="server.preset_or_values_required")

        try:
            awg_params.validate(target, spec.is_awg2)
        except ProvisioningError as e:
            raise BadRequest(e.message) from e

        with client_operation(sid, [proto_id]):
            try:
                await prov.set_protocol_params(s, sp, target)
            except (SshError, ProvisioningError) as e:
                raise BadRequest(key="server.apply_params_failed", params={"error": str(e)}) from e

            async with self.uow.transaction() as tx:
                s = await self._mutable(tx, owner_id, sid)
                sp2 = next((p for p in s.protocols if p.proto == proto_id), None)
                if sp2 is not None:
                    sp2.params_json = json.dumps(target.as_dict())
                await tx.session.flush()
                await tx.session.refresh(s)
                return server_to_dict(s, self._secret(s))

    async def set_protocol_limit(self, owner_id: str, sid: str, proto_id: str, max_clients: int | None) -> dict:
        """Мягкий лимит числа конфигов на протоколе (панельный soft-cap; None = без лимита).

        Только запись в БД, без SSH/reprovision. Лимит меньше текущей занятости задать можно —
        это просто запретит выдавать НОВЫЕ конфиги; уже выданные не трогаются.
        """
        if proto_id not in pc.PROTOCOLS:
            raise BadRequest(key="server.unknown_protocol")
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            sp = next((p for p in s.protocols if p.proto == proto_id), None)
            if sp is None:
                raise BadRequest(key="server.protocol_not_installed_on_server")
            sp.max_clients = max_clients if (max_clients is not None and max_clients > 0) else None
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def set_bandwidth_quota(
        self, owner_id: str, sid: str, quota_bytes: int | None, billing_day: int | None
    ) -> dict:
        """Квота трафика тарифа за период + день сброса (только БД). None-квота = безлимит."""
        async with self.uow.transaction() as tx:
            s = await self._mutable(tx, owner_id, sid)
            s.bandwidth_quota_bytes = quota_bytes if (quota_bytes is not None and quota_bytes > 0) else None
            s.billing_day = billing_day if (billing_day is not None and 1 <= billing_day <= 31) else None
            await tx.session.flush()
            await tx.session.refresh(s)
            return server_to_dict(s, self._secret(s))

    async def usage(self, owner_id: str, sid: str) -> dict:
        """Трафик сервера и пользователей за текущий биллинг-период (для карточки/модалки владельца)."""
        async with self.uow.query() as tx:
            s = await self._owned(tx, owner_id, sid)
            ps = period_start(time.time(), s.billing_day)
            srx, stx = await period_usage(tx.session, sid, None, ps)
            rows = (
                await tx.session.execute(
                    select(m.TrafficUsage.user_id, m.TrafficUsage.rx_bytes, m.TrafficUsage.tx_bytes, m.User.name)
                    .join(m.User, m.User.id == m.TrafficUsage.user_id)
                    .where(
                        m.TrafficUsage.server_id == sid,
                        m.TrafficUsage.user_id.isnot(None),
                        m.TrafficUsage.period_start == ps,
                    )
                    .order_by((m.TrafficUsage.rx_bytes + m.TrafficUsage.tx_bytes).desc())
                )
            ).all()
            users = []
            for uid, rx, txb, name in rows:
                users.append(
                    {
                        "userId": uid,
                        "name": name,
                        "used": int(rx) + int(txb),
                        "limit": await effective_byte_limit(tx.session, uid),
                    }
                )
            return {
                "periodStart": ps,
                "quota": s.bandwidth_quota_bytes,
                "serverUsed": srx + stx,
                "users": users,
            }

    async def set_reality(
        self,
        owner_id: str,
        sid: str,
        proto_id: str,
        *,
        rotate_short_id: bool = False,
        short_id: str | None = None,
        sni: str | None = None,
    ) -> dict:
        """Управление Xray-Reality: ротация shortId и/или смена SNI/dest с reprovision (рестарт контейнера).

        Порядок как у set_protocol_params: validate → SSH-применение → запись материала. При SSH-ошибке
        material_encrypted не меняется (иначе панель разойдётся с сервером). Клиенты (uuid) сохраняются.
        """
        if proto_id not in pc.PROTOCOLS:
            raise BadRequest(key="server.unknown_protocol")
        spec = pc.spec_by_id(proto_id)
        if spec.kind != "xray":
            raise BadRequest(key="server.reality_xray_only")

        async with chain_operation(sid):
            prov = ProvisioningService(self.uow, self.settings)
            async with self.uow.query() as tx:
                s = await self._owned_live(tx, owner_id, sid)
                await require_detached(tx, sid)
                if s.status != "online":
                    raise BadRequest(key="server.must_be_online")
                sp = next((p for p in s.protocols if p.proto == proto_id), None)
                if not sp or not sp.installed or not sp.running:
                    raise BadRequest(key="server.protocol_not_installed_or_stopped")
                material = ServerMaterial.from_dict(prov._dec(sp.material_encrypted))

            try:
                if rotate_short_id:
                    target_short_id = reality.gen_short_id()
                elif short_id is not None:
                    target_short_id = reality.validate_short_id(short_id)
                else:
                    target_short_id = material.short_id or reality.gen_short_id()
                target_sni = reality.validate_sni(sni) if sni is not None else (material.site or pc.XRAY_DEFAULT_SITE)
            except ProvisioningError as e:
                raise BadRequest(e.message) from e

            try:
                new_material = await prov.set_reality(s, sp, short_id=target_short_id, sni=target_sni)
            except (SshError, ProvisioningError) as e:
                raise BadRequest(key="server.apply_reality_failed", params={"error": str(e)}) from e

            async with self.uow.transaction() as tx:
                s = await self._mutable(tx, owner_id, sid)
                sp2 = next((p for p in s.protocols if p.proto == proto_id), None)
                if sp2 is not None:
                    sp2.material_encrypted = prov._enc(new_material.as_dict())
                await tx.session.flush()
                await tx.session.refresh(s)
                return server_to_dict(s, self._secret(s))

    async def remove_protocol(self, owner_id: str, sid: str, proto_id: str) -> dict:
        """Снять ОДИН протокол: снести контейнер + отозвать (удалить) выданные конфиги этого протокола.

        Групповой доступ (GroupServerAccess) — вендор-уровневый и остаётся, пока у вендора есть
        хоть один протокол; config-gen всё равно не отдаст конфиг по неустановленному протоколу.
        """
        async with chain_operation(sid):
            if proto_id not in pc.PROTOCOLS:
                raise BadRequest(key="server.unknown_protocol")
            spec = pc.spec_by_id(proto_id)
            prov = ProvisioningService(self.uow, self.settings)
            async with self.uow.query() as tx:
                s = await self._owned_live(tx, owner_id, sid)
                if spec.kind == "xray":
                    await require_detached(tx, sid)
            await prov.remove_protocol(s, proto_id)  # docker rm контейнера (пиры уходят вместе с ним)
            async with self.uow.transaction() as tx:
                s = await self._mutable(tx, owner_id, sid)
                sp = next((p for p in s.protocols if p.proto == proto_id), None)
                if sp is not None:
                    sp.state, sp.installed, sp.running, sp.error, sp.error_code = "absent", False, False, None, None
                # отзыв конфигов: контейнер снесён → удаляем DeviceConfig этого протокола (server, vendor, label)
                await tx.session.execute(
                    sa_delete(m.DeviceConfig).where(
                        m.DeviceConfig.server_id == sid,
                        m.DeviceConfig.vpn_type == spec.vendor,
                        m.DeviceConfig.proto == spec.label,
                    )
                )
                await ProvisioningService._refresh_vendor_flags(tx, sid, spec.vendor)
                await tx.session.flush()
                await tx.session.refresh(s)
                return server_to_dict(s, self._secret(s))
