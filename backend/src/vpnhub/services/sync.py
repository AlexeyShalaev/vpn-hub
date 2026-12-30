"""Синхронизация состояния серверов ↔ нашей БД (двунаправленно).

Сервер (контейнеры Amnezia + clientsTable/peers) — источник правды о реальном состоянии;
наша БД — зеркало + доменная модель (юзеры/устройства/доступы). Сверка ловит дрейф,
возникающий когда сервером управляют и через официальный клиент Amnezia:
- протокол удалён/остановлен на сервере → у нас installed/running/state обновятся;
- протокол установлен внешне → адаптируем (читаем ключи/параметры) и берём под управление;
- клиент отозван внешне → наш DeviceConfig помечается revoked;
- клиенты, заведённые внешне → считаются как external (не трогаем).

Безопасность: при недоступности SSH сервер пропускается целиком (никаких ложных revoke).
Протоколы в состоянии installing не трогаются (идёт фоновая установка).
"""

from __future__ import annotations

import asyncio
import json
import time
from collections import defaultdict
from datetime import UTC, datetime
from typing import Any

import structlog
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.common.retry import with_retries
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, TOPIC_SYNC, EventBus, get_event_bus
from vpnhub.infra.provisioning import component_versions
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.errors import MESSAGES
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.provisioners.openvpn import OpenVpnProvisioner
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner
from vpnhub.infra.provisioning.script_runner import DockerMissingError, list_known_containers
from vpnhub.infra.provisioning.ssh import PasswordExpiredError, SshClient, SshError
from vpnhub.infra.provisioning.stats import STATS_PROTOS, enable_stats
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow
from vpnhub.services import evidence, history
from vpnhub.services.client_gate import ProtocolBusy, client_operation, swap_mark
from vpnhub.services.limits import effective_byte_limit, period_start, period_usage
from vpnhub.services.provisioning import PROVISIONED_PROTO_IDS, PROVISIONED_VENDORS, ProvisioningService
from vpnhub.services.sync_logic import (
    ConfigRow,
    ProtocolObservation,
    desired_config_status,
    dump_pending,
    external_client_ids,
    parse_pending,
    plan_drain,
)

log = structlog.get_logger()

# Сколько ждём идущую установку, прежде чем считать «installing» зависшим и сверять его.
# Фоновая asyncio-задача не переживает рестарт приложения — иначе протокол завис бы навсегда.
INSTALLING_GRACE_SECONDS = 600

# Пер-серверный лок: сериализует sync одного сервера (scheduled run_tick И ручной POST /servers/{id}/sync
# не должны идти параллельно на одном сервере — иначе двойной счёт дельт трафика и гонки suspend/resume).
# Один процесс/один event-loop → module-level dict корректен.
_SERVER_SYNC_LOCKS: dict[str, asyncio.Lock] = {}


def _netns_suspension(proto_label: str | None) -> bool:
    """Suspension lives in volatile iptables rules inside the container (AmneziaWG)."""
    spec = pc.spec_by_label(proto_label or "")
    return spec is not None and spec.id in (pc.AWG.id, pc.AWG_LEGACY.id)


def _installing_now(sp: m.ServerProtocol) -> bool:
    """Идёт установка. Отметка старше INSTALLING_GRACE_SECONDS осталась от перезапуска панели."""
    if sp.state != "installing" or sp.updated_at is None:
        return False
    since = sp.updated_at if sp.updated_at.tzinfo else sp.updated_at.replace(tzinfo=UTC)  # SQLite отдаёт без зоны
    return (datetime.now(UTC) - since).total_seconds() < INSTALLING_GRACE_SECONDS


def _server_sync_lock(server_id: str) -> asyncio.Lock:
    lock = _SERVER_SYNC_LOCKS.get(server_id)
    if lock is None:
        lock = asyncio.Lock()
        _SERVER_SYNC_LOCKS[server_id] = lock
    return lock


class SyncService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        self.bus = bus or get_event_bus()  # realtime-сигналы (см. infra/events)

    async def sync_server(self, server_id: str) -> dict:
        # сериализуем sync одного сервера (см. _SERVER_SYNC_LOCKS)
        async with _server_sync_lock(server_id):
            async with self.uow.query() as tx:
                server = await tx.servers.get(server_id)
                # containers are down while the system is updated and restarted: nothing to conclude from that
                if server and (server.system_update or {}).get("phase") in ("updating", "restarting"):
                    return {"server": server_id, "reachable": False, "error": "system update"}
            return await self._sync_server_impl(server_id)

    async def refresh_telegram(self, server_id: str) -> None:
        """The proxy for Telegram follows the database with every sync: best effort."""
        from vpnhub.services.telegram_proxy import TelegramProxyService  # noqa: PLC0415 — cycle through servers

        try:
            await TelegramProxyService(self.uow, self.settings, self.bus).refresh(server_id)
        except Exception as e:
            log.warning("sync: telegram proxy failed", server=server_id, error=str(e))

    async def _note_password(self, server_id: str, expired: bool) -> None:
        from vpnhub.services import server_password  # noqa: PLC0415 — cycle through servers

        if await server_password.note(self.uow, server_id, expired):
            self.bus.publish(TOPIC_SERVER, server_id)

    async def read_system(self, server_id: str, *, packages: bool | None = None) -> None:
        """Facts about the operating system after a sync: best effort. packages — see refresh()."""
        from vpnhub.services.server_system import ServerSystemService  # noqa: PLC0415 — it calls sync itself

        try:
            await ServerSystemService(self.uow, self.settings, self.bus).refresh(server_id, packages=packages)
        except Exception as e:
            log.warning("sync: system facts failed", server=server_id, error=str(e))

    async def _sync_server_impl(self, server_id: str) -> dict:
        prov = ProvisioningService(self.uow, self.settings)

        # ── фаза 1: снимок нашего состояния + провизионеры с материалом ──
        async with self.uow.query() as tx:
            server = await tx.servers.get(server_id)
            if not server:
                return {"server": server_id, "reachable": False, "error": "not found"}
            endpoint = server.ip, server.ssh_port, server.protection_revision
            creds = prov.creds(server)
            # пропускаем только СВЕЖИЕ installing (идёт установка); зависшие — сверяем
            installing = {p.proto for p in server.protocols if _installing_now(p)}
            # идущая пересборка пропускается независимо от её длительности; отметки нужны фазе 3
            swap_marks = {pid: swap_mark(server_id, pid) for pid in PROVISIONED_PROTO_IDS}
            installing |= {pid for pid, mark in swap_marks.items() if mark is None}
            provs = {}  # proto_id -> provisioner (с материалом, если есть)
            for p in server.protocols:
                if p.proto in pc.PROTOCOLS and p.material_encrypted:
                    provs[p.proto] = prov.loaded_provisioner(p)
            # долг на снятие (ledger): что обязаны снять на этом сервере по протоколам
            pending_by_proto = {
                p.proto: parse_pending(p.pending_revoke_json) for p in server.protocols if p.pending_revoke_json
            }
            # протоколы, у которых мониторинг УЖЕ работает (последний сбор был ok) — их sync не трогает.
            # Для остальных stats-протоколов sync доводит мониторинг (включает точную статистику), чтобы
            # усыновлённые/внешне поставленные протоколы не остались без метрик (см. _ensure_monitoring).
            stats_ok = {p.proto for p in server.protocols if p.traffic_status == "ok"}
            hysteria_port = next((p.port for p in server.protocols if p.proto == pc.HYSTERIA2.id), "")
            empty = not any(p.installed for p in server.protocols)

        # ── фаза 2: чтение реального состояния сервера по SSH (best-effort) ──
        adopted: dict[str, tuple[dict, str | None]] = {}
        observations: dict[str, ProtocolObservation] = {}
        drained_by_proto: dict[str, set[str]] = {}  # погашенный долг на снятие (для записи в фазе 3)
        version_by_proto: dict[str, str] = {}  # версия бинарника компонента в контейнере (best-effort)
        # AWG: (base image, 3.1 fields in the live config; None = config not readable this pass)
        awg_by_proto: dict[str, tuple[str | None, bool | None]] = {}
        spare_ports: str | None = None  # Hysteria2: the range on the server ("" none, None the server did not say)
        try:
            async with SshClient(creds, connect_timeout=self.settings.monitor_timeout) as ssh:
                containers = await list_known_containers(ssh)
                observed_at = time.time()
                for pid in PROVISIONED_PROTO_IDS:
                    if pid in installing:
                        continue  # не мешаем идущей установке
                    spec = pc.spec_by_id(pid)
                    present = spec.container in containers
                    running = containers.get(spec.container, False)
                    client_ids: set[str] = set()
                    readable = False
                    if present and running:
                        try:
                            provo = await self._ensure_provisioner(ssh, spec, provs.get(pid), adopted)
                            provs[pid] = provo
                            if spec.kind == "wireguard":
                                client_ids = await provo.list_peer_ids(ssh)
                            else:
                                client_ids = await provo.list_client_ids(ssh)
                            readable = True
                        except Exception as e:  # чтение клиентов не удалось — не рискуем revoke
                            log.warning("sync: read clients failed", server=server_id, proto=pid, error=str(e))
                        try:  # версия компонента: best-effort, поддержано только для xray/hysteria2
                            ver = await component_versions.read_running_version(ssh, spec)
                            if ver:
                                version_by_proto[pid] = ver
                        except Exception as e:
                            log.warning("sync: version read failed", server=server_id, proto=pid, error=str(e))
                        if spec.kind == "wireguard":  # read-only: what the container runs, refused 3.1 configs
                            try:
                                awg_by_proto[pid] = await AwgProvisioner(spec).observe(ssh)
                            except Exception as e:
                                log.warning("sync: awg observe failed", server=server_id, proto=pid, error=str(e))
                        if isinstance(hysteria := provs.get(pid), HysteriaProvisioner):
                            try:
                                spare_ports = await hysteria.read_ports(ssh, endpoint[0], hysteria_port)
                            except Exception as e:
                                log.warning("sync: spare ports read failed", server=server_id, error=str(e))
                        # доводим мониторинг: включаем точную статистику, если её ещё нет (усыновлённые/
                        # внешне поставленные протоколы через _install_one не проходили). Идемпотентно.
                        await self._ensure_monitoring(ssh, server_id, spec, stats_ok)
                    obs = ProtocolObservation(pid, present, running, readable, client_ids)
                    observations[pid] = obs
                    # гасим долг на снятие для протокола в рамках уже открытой SSH-сессии
                    pending = pending_by_proto.get(pid)
                    if pending:
                        drained = await self._drain_pending(ssh, server_id, pid, pending, obs, provs.get(pid))
                        if drained:
                            drained_by_proto[pid] = drained
                            obs.client_ids -= drained  # снятые не считаем external в этом же тике
        except (SshError, OSError) as e:
            if empty and isinstance(e, DockerMissingError):  # a new server: nothing to compare, and that is fine
                await self._note_password(server_id, False)
                return {"server": server_id, "reachable": True}
            log.info("sync: server unreachable", server=server_id, error=str(e))
            if isinstance(e, PasswordExpiredError):
                await self._note_password(server_id, True)
            return {"server": server_id, "reachable": False, "error": str(e)}

        await self._note_password(server_id, False)

        # запасные порты Hysteria2: открыты ли они, видно только снаружи
        hop_fields: dict[str, str] | None = None
        hysteria = provs.get(pc.HYSTERIA2.id)
        if isinstance(hysteria, HysteriaProvisioner) and await hysteria.check_ports(
            endpoint[0], hysteria_port, spare_ports
        ):
            hop_fields = {"hop_ports": hysteria.material.hop_ports, "hop_host": hysteria.material.hop_host}

        # ── фаза 3: сверка и запись в БД ──
        result = await self._apply(
            server_id,
            installing,
            observations,
            adopted,
            drained_by_proto,
            version_by_proto,
            endpoint=endpoint,
            observed_at=observed_at,
            awg_by_proto=awg_by_proto,
            swap_marks=swap_marks,
            hop_fields=hop_fields,
        )
        if result.get("error"):
            return result

        # Сбор трафика перенесён в monitor-тик (HostMetricsService.collect_for) — та же SSH-сессия, что
        # и хост-метрики, чаще (monitor_interval) и с честным health-статусом. Здесь трафик не собираем.

        # ── фаза 4: честная отсечка по лимиту трафика (suspend/resume; Этап 3b) ──
        try:
            await self._reconcile_byte_limits(server_id, prov)
        except Exception as e:  # отсечка best-effort — не роняет результат sync
            log.warning("sync: byte-limit reconcile failed", server=server_id, error=str(e))
        return result

    async def _reconcile_byte_limits(self, server_id: str, prov: ProvisioningService) -> None:
        """Suspend доступ пользователей, превысивших лимит трафика на сервере за текущий период, и
        resume вернувшихся под лимит (в т.ч. после сброса периода / повышения лимита). Материал
        сохраняется — пользователю не нужно перевставлять конфиг (см. provisioners.*.suspend_client).
        """
        # (cfg_id, client_id, (server_id, proto_label, material))
        to_suspend: list[tuple[str, str, tuple[str, str, Any]]] = []
        to_resume: list[tuple[str, str, tuple[str, str, Any]]] = []
        # AWG suspends with iptables rules in the container's network namespace. A container rebuild,
        # restart or host reboot drops them while the config stays "suspended" in the DB, so they are
        # re-applied every sync (idempotent `-C || -I`, no restart). Other protocols persist suspension
        # in their own config and are not touched again.
        to_reassert: list[tuple[str, str, Any]] = []
        async with self.uow.query() as tx:
            server = await tx.servers.get(server_id)
            if not server:
                return
            ps = period_start(time.time(), server.billing_day)
            rows = (
                await tx.session.execute(
                    select(m.DeviceConfig, m.Device.user_id)
                    .join(m.Device, m.Device.id == m.DeviceConfig.device_id)
                    .where(
                        m.DeviceConfig.server_id == server_id,
                        m.DeviceConfig.client_id.isnot(None),
                        m.DeviceConfig.vpn_type.in_(list(PROVISIONED_VENDORS)),
                        m.DeviceConfig.status.in_(["active", "suspended", "paused"]),
                    )
                )
            ).all()
            by_user: dict[str, list[m.DeviceConfig]] = defaultdict(list)
            for cfg, uid in rows:
                if cfg.status == "paused":
                    # manual pause is owned by the owner, never by the limit; for AWG it lives in the same
                    # volatile netns rules, so it is re-applied regardless of the limit
                    if _netns_suspension(cfg.proto):
                        to_reassert.append((server_id, cfg.proto or "", prov.material_from_config(cfg)))
                    continue
                if uid:
                    by_user[uid].append(cfg)
            for uid, cfgs in by_user.items():
                limit = await effective_byte_limit(tx.session, uid)
                over = False
                if limit is not None:
                    urx, utx = await period_usage(tx.session, server_id, uid, ps)
                    over = (urx + utx) >= limit
                for cfg in cfgs:
                    ref = (server_id, cfg.proto or "", prov.material_from_config(cfg))
                    if over and cfg.status == "active":
                        to_suspend.append((cfg.id, cfg.client_id or "", ref))
                    elif not over and cfg.status == "suspended":
                        to_resume.append((cfg.id, cfg.client_id or "", ref))
                    elif over and _netns_suspension(cfg.proto):
                        to_reassert.append(ref)

        await self._apply_reconcile(prov, to_suspend, suspend=True)
        await self._apply_reconcile(prov, to_resume, suspend=False)
        if to_reassert:
            await prov.suspend_configs(to_reassert)

    async def _apply_reconcile(
        self, prov: ProvisioningService, items: list[tuple[str, str, tuple[str, str, Any]]], *, suspend: bool
    ) -> None:
        if not items:
            return
        new_status = "suspended" if suspend else "active"
        by_proto: dict[tuple[str, str], list[tuple[str, str, tuple[str, str, Any]]]] = defaultdict(list)
        for item in items:
            by_proto[item[2][:2]].append(item)
        for (server_id, label), group in by_proto.items():
            spec = pc.spec_by_label(label)
            try:
                # пересборка возвращает отсечку по статусам из БД: статус пишем до того, как она начнётся
                with client_operation(server_id, [spec.id] if spec else []):
                    refs = [ref for _cfg_id, _cid, ref in group]
                    done = await (prov.suspend_configs(refs) if suspend else prov.resume_configs(refs))
                    async with self.uow.transaction() as tx:
                        for cfg_id, client_id, _ref in group:
                            if client_id in done:
                                obj = await tx.session.get(m.DeviceConfig, cfg_id)
                                if obj is not None:
                                    obj.status = new_status
            except ProtocolBusy:
                continue  # следующая сверка повторит

    async def _drain_pending(
        self, ssh: SshClient, server_id: str, pid: str, pending: set[str], obs: ProtocolObservation, provo: Any
    ) -> set[str]:
        """Погасить долг на снятие для протокола → множество погашенных client_id.

        revoke идемпотентен (снятие отсутствующего — no-op), поэтому ретраи безопасны;
        снимаем только client_id из нашего ledger → внешних клиентов не трогаем.
        Контейнер пересобирают — долг остаётся: копия состояния вернула бы снятого клиента.
        """
        try:
            with client_operation(server_id, [pid]):
                return await self._drain_open(ssh, server_id, pid, pending, obs, provo)
        except ProtocolBusy:
            return set()

    async def _drain_open(
        self, ssh: SshClient, server_id: str, pid: str, pending: set[str], obs: ProtocolObservation, provo: Any
    ) -> set[str]:
        to_revoke, drained = plan_drain(pending, obs)
        drained = set(drained)
        if to_revoke and isinstance(provo, XrayProvisioner):
            try:
                await provo.change_clients(ssh, set(to_revoke), remove=True, revoke=True)
                drained.update(to_revoke)
            except Exception:
                log.warning("sync: xray revoke pending", server=server_id, proto=pid, count=len(to_revoke))
            return drained
        for cid in to_revoke:
            if provo is None:
                break  # нечем снимать (нет материала) — оставляем долг до следующего тика
            try:
                await with_retries(lambda cid=cid: provo.revoke_client(ssh, cid), retry_on=(SshError, OSError))  # type: ignore[misc]  # mypy не выводит тип default-параметра lambda
                drained.add(cid)
            except Exception as e:  # один сбойный клиент не роняет остальных; долг остаётся
                log.warning("sync: drain revoke failed", server=server_id, proto=pid, client=cid, error=str(e))
        if pending - drained:
            log.info("sync: revoke debt outstanding", server=server_id, proto=pid, remaining=len(pending - drained))
        return drained

    async def _ensure_provisioner(self, ssh: SshClient, spec: Any, existing: Any, adopted: Any) -> Any:
        """Вернуть провизионер с материалом; при отсутствии — адаптировать (прочитать с сервера)."""
        if existing is not None:
            return existing
        if spec.kind == "wireguard":
            material, params = await AwgProvisioner(spec).adopt(ssh)
            adopted[spec.id] = (material.as_dict(), json.dumps(params.as_dict()))
            return AwgProvisioner(spec, params=params, material=material)
        if spec.kind == "openvpn":
            material = await OpenVpnProvisioner(spec).adopt(ssh)
            adopted[spec.id] = (material.as_dict(), None)
            return OpenVpnProvisioner(spec, material=material)
        if spec.kind == "outline":
            material = await OutlineProvisioner(spec).adopt(ssh)
            adopted[spec.id] = (material.as_dict(), None)
            return OutlineProvisioner(spec, material=material)
        if spec.kind == "hysteria2":
            material = await HysteriaProvisioner(spec).adopt(ssh)
            adopted[spec.id] = (material.as_dict(), None)
            return HysteriaProvisioner(spec, material=material)
        material = await XrayProvisioner(spec).adopt(ssh)
        adopted[spec.id] = (material.as_dict(), None)
        return XrayProvisioner(spec, material=material)

    async def _ensure_monitoring(self, ssh: SshClient, server_id: str, spec: Any, stats_ok: set[str]) -> None:
        """Доводит мониторинг протокола: включает точную статистику, если её ещё нет (best-effort).

        Гарантия «система всегда доделывает мониторинг»: усыновлённые/внешне поставленные stats-протоколы
        не проходили `_install_one` — здесь sync их подхватывает. Пропускаем, если мониторинг уже работал
        (`traffic_status == "ok"`), чтобы не дёргать контейнер каждый тик. Гейт `stats_auto_enable`.
        `enable_stats` идемпотентен: рестарт только при реальном изменении конфига.
        """
        if spec.id not in STATS_PROTOS or spec.id in stats_ok or not self.settings.stats_auto_enable:
            return
        try:
            await enable_stats(spec, ssh)
        except Exception as e:
            log.warning("sync: ensure monitoring failed", server=server_id, proto=spec.id, error=str(e))

    async def _apply(
        self,
        server_id: str,
        installing: set[str],
        observations: dict[str, ProtocolObservation],
        adopted: dict,
        drained_by_proto: dict[str, set[str]],
        version_by_proto: dict[str, str],
        *,
        endpoint: tuple[str, str, int] | None = None,
        observed_at: float | None = None,
        awg_by_proto: dict[str, tuple[str | None, bool | None]] | None = None,
        swap_marks: dict[str, int | None] | None = None,
        hop_fields: dict[str, str] | None = None,
    ) -> dict:
        revoked = active = external = 0
        async with self.uow.transaction() as tx:
            server = await tx.session.get(m.Server, server_id, with_for_update=True)
            if not server:
                return {"server": server_id, "reachable": True, "error": "deleted mid-sync"}
            if (
                server.archived_at is not None
                or server.protection_mode != "normal"
                or (endpoint is not None and endpoint != (server.ip, server.ssh_port, server.protection_revision))
            ):
                return {"server": server_id, "reachable": True, "error": "target changed mid-sync"}
            # установка или пересборка началась уже после снимка фазы 1: наблюдение могло застать узел без
            # контейнера. Записать его — значит снять отметку installing и отозвать живые конфиги.
            started = {p.proto for p in server.protocols if _installing_now(p)} - installing
            started |= {pid for pid, mark in (swap_marks or {}).items() if swap_mark(server_id, pid) != mark}
            observations = {pid: obs for pid, obs in observations.items() if pid not in started}
            if observed_at is not None:
                evidence.record_services(server, observations, observed_at)
                history.record_snapshot(tx, server, evidence.observations(server, self.settings), observed_at, "docker")

            rows = list(
                (
                    await tx.session.execute(
                        select(m.DeviceConfig).where(
                            m.DeviceConfig.server_id == server_id,
                            m.DeviceConfig.vpn_type.in_(list(PROVISIONED_VENDORS)),
                        )
                    )
                )
                .scalars()
                .all()
            )
            our_ids_by_proto: dict[str, set[str]] = defaultdict(set)
            for c in rows:
                spec = pc.spec_by_label(c.proto or "")
                if spec and c.client_id:
                    our_ids_by_proto[spec.id].add(c.client_id)

            sp_by_proto = {p.proto: p for p in server.protocols}
            for pid, obs in observations.items():
                spec = pc.spec_by_id(pid)
                sp = sp_by_proto.get(pid)
                if obs.present:
                    if sp is None:
                        sp = m.ServerProtocol(
                            server_id=server_id, vendor=spec.vendor, proto=pid,
                            container=spec.container, port=spec.default_port,
                        )  # fmt: skip
                        tx.session.add(sp)
                        await tx.session.flush()
                    sp.installed = True
                    sp.running = obs.running
                    if pid in adopted:
                        material_dict, params_json = adopted[pid]
                        sp.material_encrypted = encrypt_secret(self.settings.secret_key, json.dumps(material_dict))
                        if params_json:
                            sp.params_json = params_json
                        sp.state = "installed"
                    else:
                        sp.state = "installed" if sp.material_encrypted else "external"
                    if spec.kind == "hysteria2" and hop_fields and sp.material_encrypted:
                        material = json.loads(decrypt_secret(self.settings.secret_key, sp.material_encrypted))
                        sp.material_encrypted = encrypt_secret(
                            self.settings.secret_key, json.dumps(material | hop_fields)
                        )
                    ext = external_client_ids(obs, our_ids_by_proto.get(pid, set()))
                    sp.external_clients = len(ext)
                    external += len(ext)
                    if pid in version_by_proto:  # прочитанную версию компонента сохраняем как есть
                        if sp.image_version and sp.image_version != version_by_proto[pid] and observed_at is not None:
                            history.record(
                                tx,
                                server_id,
                                owner_id=server.owner_user_id,
                                stage="service",
                                source="docker",
                                protocol=pid,
                                transport=None,
                                at=observed_at,
                                result="changed",
                                reason="version",
                            )
                        sp.image_version = version_by_proto[pid]
                    if awg_by_proto and pid in awg_by_proto:
                        image, new_fields = awg_by_proto[pid]
                        if image and sp.observed_image and image != sp.observed_image and observed_at is not None:
                            history.record(
                                tx,
                                server_id,
                                owner_id=server.owner_user_id,
                                stage="service",
                                source="docker",
                                protocol=pid,
                                transport=None,
                                at=observed_at,
                                result="changed",
                                reason="version",
                            )
                        sp.observed_image = image
                        # Hub refuses to manage 3.1 configs: say so instead of a generic error. An unreadable
                        # config (None) proves nothing either way, so the previous verdict stays.
                        if new_fields is True:
                            sp.state, sp.error_code, sp.error = "error", "awg_unsupported", MESSAGES["awg_unsupported"]
                        elif new_fields is False and sp.error_code == "awg_unsupported":
                            sp.error_code = sp.error = None
                        elif new_fields is None and sp.error_code == "awg_unsupported":
                            sp.state = "error"
                elif sp is not None:
                    sp.installed = sp.running = False
                    sp.state = "absent"
                    sp.external_clients = 0

            # гасим погашенный долг на снятие: перечитываем из свежей строки и вычитаем только
            # снятое в этом тике → конкурентные enqueue (между фазой 1 и 3) не теряются
            for pid, drained in drained_by_proto.items():
                sp = sp_by_proto.get(pid)
                if sp is not None:
                    sp.pending_revoke_json = dump_pending(parse_pending(sp.pending_revoke_json) - drained)

            for c in rows:
                spec = pc.spec_by_label(c.proto or "")
                if not spec:
                    continue
                # НЕ трогаем намеренно приостановленные: по лимиту трафика (suspended, Этап 3b) или
                # вручную владельцем (paused). Для xray/hysteria suspend убирает клиента из живого
                # листинга, и presence-реконсиляция иначе пометила бы конфиг revoked (слот освобождён,
                # resume уже не случится). Статусом suspended управляет только _reconcile_byte_limits,
                # статусом paused — только ручные pause/resume в ServerAccessService.
                if c.status in ("suspended", "paused"):
                    continue
                new = desired_config_status(ConfigRow(c.id, spec.id, c.client_id or ""), observations)
                if new and c.status != new:
                    c.status = new
                if (new or c.status) == "revoked":
                    revoked += 1
                elif (new or c.status) == "active":
                    active += 1

            for vendor in PROVISIONED_VENDORS:
                vpn = next((v for v in server.vpns if v.type == vendor), None)
                protos = [p for p in server.protocols if p.vendor == vendor]
                if vpn and protos:
                    vpn.installed = any(p.installed for p in protos)
                    vpn.running = any(p.running for p in protos)
            await tx.session.flush()

        return {
            "server": server_id,
            "reachable": True,
            "protocols": {pid: {"present": o.present, "running": o.running} for pid, o in observations.items()},
            "configs": {"active": active, "revoked": revoked},
            "external": external,
            "drained": sum(len(v) for v in drained_by_proto.values()),
        }

    async def run_tick(self) -> int:
        from vpnhub.services.server_system import ServerSystemService  # noqa: PLC0415 — it calls sync itself

        await ServerSystemService(self.uow, self.settings, self.bus).resume()
        async with self.uow.query() as tx:
            ids = [s.id for s in await tx.servers.active() if s.protection_mode == "normal"]  # архивные не сверяем
        done = 0
        for sid in ids:
            try:
                result = await self.sync_server(sid)
                done += 1
                if result.get("reachable"):
                    await self.read_system(sid)
                    await self.refresh_telegram(sid)
            except Exception as e:  # один сбойный сервер не должен ронять тик
                log.warning("sync tick: server failed", server=sid, error=str(e))
        if ids:
            log.info("sync tick", total=len(ids), done=done)
        if done:
            # сверка могла изменить installed/running/state и статусы конфигов — пуш сигнала.
            # Сигнал коарс-грейн (без id): фронт инвалидирует ["servers"] и активный ["server", id].
            self.bus.publish(TOPIC_SYNC)
            self.bus.publish(TOPIC_SERVER)
        return done
