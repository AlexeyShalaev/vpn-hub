"""Оркестрация реального provisioning Amnezia поверх infra/provisioning.

Связывает БД (ServerProtocol/DeviceConfig) и SSH-библиотеку: установка протоколов,
жизненный цикл контейнеров, проверка статуса, add/revoke клиентов и сборка артефактов.

Установка (3 контейнера, docker build --no-cache --pull) — минуты, поэтому запускается
фоновой задачей; состояние отражается в ServerProtocol.state (installing|installed|error).
"""

from __future__ import annotations

import asyncio
import json
import time
from collections import defaultdict
from collections.abc import Iterable
from typing import Any

import structlog
from sqlalchemy import select

from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.events import TOPIC_SERVER, EventBus, get_event_bus
from vpnhub.infra.provisioning import awg_builds, component_versions, errors, templates
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.awg_params import AwgParams
from vpnhub.infra.provisioning.provisioners import ClientMaterial, ConfigArtifact, ServerMaterial
from vpnhub.infra.provisioning.provisioners.awg import AwgProvisioner
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.provisioners.openvpn import OpenVpnProvisioner
from vpnhub.infra.provisioning.provisioners.outline import OutlineProvisioner
from vpnhub.infra.provisioning.provisioners.xray import XrayProvisioner
from vpnhub.infra.provisioning.remediation import FIXES
from vpnhub.infra.provisioning.script_runner import RebuildError, already_installed_containers, remove_container
from vpnhub.infra.provisioning.ssh import ServerCreds, SshClient, SshError
from vpnhub.infra.provisioning.stats import STATS_PROTOS, enable_stats
from vpnhub.infra.security import decrypt_secret, encrypt_secret
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services import history
from vpnhub.services.client_gate import ProtocolBusy, client_operation, container_swap
from vpnhub.services.protection import guarded_creds
from vpnhub.services.sync_logic import dump_pending, parse_pending

log = structlog.get_logger()

# протоколы по вендору — единый источник в constants.VENDOR_PROTOS
AMNEZIA_PROTO_IDS = pc.VENDOR_PROTOS[pc.VENDOR_AMNEZIA]
OPENVPN_PROTO_IDS = pc.VENDOR_PROTOS[pc.VENDOR_OPENVPN]
OUTLINE_PROTO_IDS = pc.VENDOR_PROTOS[pc.VENDOR_OUTLINE]
HYSTERIA2_PROTO_IDS = pc.VENDOR_PROTOS[pc.VENDOR_HYSTERIA2]
# все протоколы с реальным provisioning (для сверки/reconcile)
PROVISIONED_PROTO_IDS = AMNEZIA_PROTO_IDS + OPENVPN_PROTO_IDS + OUTLINE_PROTO_IDS + HYSTERIA2_PROTO_IDS
PROVISIONED_VENDORS = (pc.VENDOR_AMNEZIA, pc.VENDOR_OPENVPN, pc.VENDOR_OUTLINE, pc.VENDOR_HYSTERIA2)

# держим ссылки на фоновые задачи, чтобы их не собрал GC
_bg_tasks: set[asyncio.Task] = set()

RevokeRef = tuple[str, str, str]  # (server_id, proto_label, client_id)


async def _ledgers(tx: UowTransaction, refs: list[RevokeRef]) -> dict[m.ServerProtocol, set[str]]:
    """ServerProtocol rows that hold the revoke ledger for these refs, with their client ids."""
    by_proto: dict[tuple[str, str], set[str]] = defaultdict(set)
    for server_id, proto_label, client_id in refs:
        spec = pc.spec_by_label(proto_label)
        if spec and client_id:
            by_proto[(server_id, spec.id)].add(client_id)
    out: dict[m.ServerProtocol, set[str]] = {}
    for (server_id, proto_id), cids in by_proto.items():
        sp = (
            await tx.session.execute(
                select(m.ServerProtocol).where(
                    m.ServerProtocol.server_id == server_id, m.ServerProtocol.proto == proto_id
                )
            )
        ).scalar_one_or_none()
        if sp is not None:
            out[sp] = cids
    return out


async def record_pending_revoke(tx: UowTransaction, refs: list[RevokeRef]) -> set[RevokeRef]:
    """Add client ids to the per-protocol revoke ledger. Sync revokes them once SSH is allowed.

    Returns the refs that were recorded; a ref without a ledger row (unknown protocol) is not.
    """
    ledgers = await _ledgers(tx, refs)
    for sp, cids in ledgers.items():
        sp.pending_revoke_json = dump_pending(parse_pending(sp.pending_revoke_json) | cids)
    covered = {(sp.server_id, sp.proto) for sp in ledgers}
    return {ref for ref in refs if ref[2] and (spec := pc.spec_by_label(ref[1])) and (ref[0], spec.id) in covered}


async def settle_pending_revoke(tx: UowTransaction, refs: list[RevokeRef]) -> None:
    """Drop confirmed revocations from the ledger so the owner sees only real debt."""
    for sp, cids in (await _ledgers(tx, refs)).items():
        sp.pending_revoke_json = dump_pending(parse_pending(sp.pending_revoke_json) - cids)


def _spawn(coro: Any) -> None:
    task = asyncio.ensure_future(coro)
    _bg_tasks.add(task)
    task.add_done_callback(_bg_tasks.discard)


def _require_drained(drained: bool, spec: pc.ProtoSpec) -> None:
    if not drained:
        code = "awg_clients_busy" if spec.kind == "wireguard" else "rebuild_clients_busy"
        raise RebuildError(errors.make(code), intact=True)


class ProvisioningService:
    def __init__(self, uow: Uow, settings: Settings, bus: EventBus | None = None) -> None:
        self.uow = uow
        self.settings = settings
        # шина realtime-сигналов: ad-hoc-конструкции (uow, settings) берут модульный синглтон,
        # DI прокидывает тот же инстанс — publisher и SSE-subscriber видят одну шину.
        self.bus = bus or get_event_bus()

    # ------------------------------------------------------------ helpers ---

    def creds(self, server: m.Server) -> ServerCreds:
        return guarded_creds(self.uow, server, self.settings.secret_key)

    def _enc(self, obj: dict) -> str:
        return encrypt_secret(self.settings.secret_key, json.dumps(obj))

    def _dec(self, token: str | None) -> dict:
        raw = decrypt_secret(self.settings.secret_key, token or "") if token else ""
        return json.loads(raw) if raw else {}

    def loaded_provisioner(
        self, sp: m.ServerProtocol
    ) -> AwgProvisioner | XrayProvisioner | OpenVpnProvisioner | OutlineProvisioner | HysteriaProvisioner:
        spec = pc.spec_by_id(sp.proto)
        material = ServerMaterial.from_dict(self._dec(sp.material_encrypted))
        if spec.kind == "xray":
            return XrayProvisioner(spec, material=material)
        if spec.kind == "openvpn":
            return OpenVpnProvisioner(spec, material=material)
        if spec.kind == "outline":
            return OutlineProvisioner(spec, material=material)
        if spec.kind == "hysteria2":
            return HysteriaProvisioner(spec, material=material)
        params = AwgParams.from_dict(json.loads(sp.params_json)) if sp.params_json else None
        return AwgProvisioner(spec, params=params, material=material)

    @staticmethod
    async def _get_sp(tx: UowTransaction, server_id: str, proto_id: str) -> m.ServerProtocol | None:
        res = await tx.session.execute(
            select(m.ServerProtocol).where(m.ServerProtocol.server_id == server_id, m.ServerProtocol.proto == proto_id)
        )
        return res.scalar_one_or_none()

    async def _get_or_create_sp(self, tx: UowTransaction, server_id: str, proto_id: str) -> m.ServerProtocol:
        sp = await self._get_sp(tx, server_id, proto_id)
        if sp is None:
            spec = pc.spec_by_id(proto_id)
            sp = m.ServerProtocol(
                server_id=server_id,
                vendor=spec.vendor,
                proto=proto_id,
                container=spec.container,
                port=spec.default_port,
                state="absent",
            )
            tx.session.add(sp)
            await tx.session.flush()
        return sp

    @staticmethod
    async def require_not_busy(tx: UowTransaction, server_id: str, proto_labels: Iterable[str]) -> None:
        """Refuse client operations on a protocol that is being installed or rebuilt.

        A rebuild copies the container state back after the swap, so a peer added, revoked, paused or
        resumed meanwhile would be silently undone. Callers that must not lose a revoke use the
        pending-revoke ledger instead (revoke_on_servers leaves such clients unconfirmed).
        """
        ids = {spec.id for label in proto_labels if (spec := pc.spec_by_label(label or ""))}
        if not ids:
            return
        busy = await tx.session.scalar(
            select(m.ServerProtocol.id).where(
                m.ServerProtocol.server_id == server_id,
                m.ServerProtocol.proto.in_(ids),
                m.ServerProtocol.state == "installing",
            )
        )
        if busy is not None:
            raise BadRequest(key="server.protocol_busy")

    @staticmethod
    async def _refresh_vendor_flags(tx: UowTransaction, server_id: str, vendor: str) -> None:
        """Свести ServerVpn(vendor).installed/running из per-protocol состояния (any)."""
        server = await tx.servers.get(server_id)
        if not server:
            return
        protos = [p for p in server.protocols if p.vendor == vendor]
        vpn = next((v for v in server.vpns if v.type == vendor), None)
        if vpn:
            vpn.installed = any(p.installed for p in protos)
            vpn.running = any(p.running for p in protos)

    # -------------------------------------------------- install (фоново) ---

    @staticmethod
    def resolve_proto_ids(vendor: str, proto_ids: tuple[str, ...] | list[str] | None) -> tuple[str, ...]:
        """Подмножество протоколов вендора в каталожном порядке; None/пусто → все протоколы вендора."""
        allowed = pc.VENDOR_PROTOS[vendor]
        if not proto_ids:
            return allowed
        wanted = set(proto_ids)
        return tuple(p for p in allowed if p in wanted)

    async def mark_installing(
        self, tx: UowTransaction, server_id: str, vendor: str, proto_ids: tuple[str, ...] | list[str] | None = None
    ) -> None:
        """Пометить выбранные протоколы вендора как installing (перед фоновой установкой; None → все)."""
        planned = self.resolve_proto_ids(vendor, proto_ids)
        # порт прокси Telegram: Docker сказал бы только «порт занят», и уже после удаления старого контейнера
        proxy = await tx.session.get(m.TelegramProxy, server_id)
        specs = [pc.spec_by_id(proto_id) for proto_id in planned]
        if proxy and any(s.transport == "tcp" and s.default_port == str(proxy.port) for s in specs):
            raise BadRequest(key="server.port_held_by_telegram", params={"port": proxy.port})
        for proto_id in planned:
            sp = await self._get_or_create_sp(tx, server_id, proto_id)
            sp.state, sp.error, sp.error_code, sp.installed, sp.running = "installing", None, None, False, False

    def schedule_install(
        self,
        server_id: str,
        vendor: str,
        proto_ids: tuple[str, ...] | list[str] | None = None,
        *,
        revision: int,
        builds: dict[str, str] | None = None,
    ) -> None:
        """builds: proto_id → AmneziaWG manifest build id (validated by the caller); missing → default."""
        _spawn(
            self._install_vendor(
                server_id, vendor, tuple(proto_ids) if proto_ids else None, revision=revision, builds=builds
            )
        )

    async def _install_vendor(
        self,
        server_id: str,
        vendor: str,
        proto_ids: tuple[str, ...] | None = None,
        *,
        revision: int,
        builds: dict[str, str] | None = None,
    ) -> None:
        async with self.uow.query() as tx:
            server = await tx.servers.get(server_id)
            if not server or server.protection_revision != revision or server.protection_mode != "normal":
                return
            creds = self.creds(server)
            server_ip, server_name = server.ip, server.name

        for proto_id in self.resolve_proto_ids(vendor, proto_ids):
            build = awg_builds.get((builds or {}).get(proto_id))
            await self._install_one(server_id, proto_id, creds, server_ip, server_name, build=build)

        async with self.uow.transaction() as tx:
            await self._refresh_vendor_flags(tx, server_id, vendor)

    async def _install_one(
        self,
        server_id: str,
        proto_id: str,
        creds: ServerCreds,
        server_ip: str,
        name: str,
        *,
        build: awg_builds.AwgBuild | None = None,
    ) -> None:
        spec = pc.spec_by_id(proto_id)
        params = AwgProvisioner.new_params(spec.is_awg2) if spec.kind == "wireguard" else None
        awg = AwgProvisioner(spec, params=params, build=build) if spec.kind == "wireguard" else None
        hysteria = HysteriaProvisioner(spec) if spec.kind == "hysteria2" else None
        ports: str | None = None
        try:
            async with SshClient(creds) as ssh:
                if awg is not None:
                    material = await awg.install(ssh, server_ip, spec.default_port)
                elif spec.kind == "openvpn":
                    material = await OpenVpnProvisioner(spec).install(ssh, server_ip, spec.default_port)
                elif spec.kind == "outline":
                    material = await OutlineProvisioner(spec).install(ssh, server_ip, spec.default_port)
                elif hysteria is not None:
                    material = await hysteria.install(ssh, server_ip, spec.default_port)
                else:
                    material = await XrayProvisioner(spec).install(
                        ssh, server_ip, spec.default_port, pc.XRAY_DEFAULT_SITE
                    )
                # точная статистика (Stats API/trafficStats) — включаем сразу при установке, чтобы
                # per-client трафик/онлайн собирался с первого клиента (не дожидаясь ручной кнопки).
                # best-effort: провал не роняет установку; рестарт незаметен — клиентов ещё нет.
                if spec.id in STATS_PROTOS and self.settings.stats_auto_enable:
                    try:
                        await enable_stats(spec, ssh)
                    except Exception as e:
                        log.warning("enable_stats on install failed", server=server_id, proto=proto_id, error=str(e))
                if hysteria is not None:
                    ports = await self._open_ports(ssh, hysteria, server_id, server_ip, spec.default_port)
            if hysteria is not None:
                await hysteria.check_ports(server_ip, spec.default_port, ports)
                material = hysteria.material
            async with self.uow.transaction() as tx:
                sp = await self._get_or_create_sp(tx, server_id, proto_id)
                sp.state, sp.installed, sp.running, sp.error, sp.error_code = "installed", True, True, None, None
                sp.container, sp.port = spec.container, spec.default_port
                sp.material_encrypted = self._enc(material.as_dict())
                if params is not None:
                    sp.params_json = json.dumps(params.as_dict())
                if awg is not None:  # what this install was built from; sync fills observed_image
                    sp.build_id, sp.build_image, sp.observed_image = awg.build.id, awg.build.image, None
                await self._refresh_vendor_flags(tx, server_id, spec.vendor)  # видно сразу, не дожидаясь всех
            self.bus.publish(TOPIC_SERVER, server_id)  # пуш: прогресс установки виден без поллинга
            log.info("protocol installed", server=server_id, proto=proto_id)
        except Exception as e:  # фоновая задача: любая ошибка → error-состояние, не роняем loop
            # стабильный код для движка подсказок: ProvisioningError.code, ssh — для транспортных сбоев
            code = getattr(e, "code", None) or ("ssh" if isinstance(e, SshError) else "internal")
            async with self.uow.transaction() as tx:
                sp = await self._get_or_create_sp(tx, server_id, proto_id)
                sp.state, sp.installed, sp.running, sp.error, sp.error_code = "error", False, False, str(e), code
                await self._refresh_vendor_flags(tx, server_id, spec.vendor)
            self.bus.publish(TOPIC_SERVER, server_id)  # пуш: ошибка видна без ожидания поллинга
            log.warning("protocol install failed", server=server_id, proto=proto_id, error=str(e))

    async def _open_ports(
        self, ssh: SshClient, hysteria: HysteriaProvisioner, server_id: str, server_ip: str, port: str
    ) -> str | None:
        try:
            return await hysteria.open_ports(ssh, server_ip, port)
        except Exception as e:  # without spare ports the protocol works as before
            log.warning("hysteria2: spare ports failed", server=server_id, error=str(e))
            return None

    # ------------------------------------ update that keeps people's keys ---

    def schedule_rebuild(self, server_id: str, proto_id: str, build_id: str | None = None, *, revision: int) -> None:
        """build_id: the AmneziaWG build to move to; Hysteria2 has one version, that of this release."""
        _spawn(self._rebuild_one(server_id, proto_id, build_id, revision=revision))

    async def _rebuild_one(self, server_id: str, proto_id: str, build_id: str | None, *, revision: int) -> None:
        """Wait for client operations already running on the container, then rebuild it (see client_gate)."""
        async with container_swap(server_id, proto_id) as drained:
            await self._rebuild_drained(server_id, proto_id, build_id, revision=revision, drained=drained)

    async def _rebuild_drained(
        self, server_id: str, proto_id: str, build_id: str | None, *, revision: int, drained: bool
    ) -> None:
        """Rebuild one container keeping the keys: AmneziaWG from another build of the same profile, Hysteria2
        from the version of this release.

        Called only after ServerService.update_protocol has checked that there is something to update.
        A failure before the old container was replaced leaves it running (installed/running stay true);
        any failure after that, or one that cannot be classified, marks it not running.
        """
        build = awg_builds.get(build_id)
        async with self.uow.query() as tx:
            server = await tx.servers.get(server_id)
            sp = await self._get_sp(tx, server_id, proto_id)
            if not server or sp is None or server.protection_revision != revision or server.protection_mode != "normal":
                return
            creds = self.creds(server)
            server_ip = server.ip
            loaded = self.loaded_provisioner(sp)
            port = sp.port or loaded.spec.default_port
        if isinstance(loaded, AwgProvisioner) and build is not None:
            loaded = AwgProvisioner(loaded.spec, params=loaded.params, material=loaded.material, build=build)
        elif not isinstance(loaded, HysteriaProvisioner):
            return
        intact, error, code, started = True, None, None, False
        found: dict[str, Any] = {}  # columns of ServerProtocol that the new container changes
        try:
            _require_drained(drained, loaded.spec)
            async with SshClient(creds) as ssh:
                started = True
                if isinstance(loaded, AwgProvisioner):
                    found = await self._rebuild_awg(ssh, loaded, server_id, server_ip, port)
                else:
                    found = await self._rebuild_hysteria(ssh, loaded, server_id, server_ip, port)
        except Exception as e:
            # only a RebuildError knows whether the old container survived; nothing ran before `started`
            intact = e.intact if isinstance(e, RebuildError) else not started
            error = str(e)
            code = getattr(e, "code", None) or ("ssh" if isinstance(e, SshError) else "internal")
        async with self.uow.transaction() as tx:
            sp = await self._get_or_create_sp(tx, server_id, proto_id)
            previous = sp.build_id or sp.image_version
            if error is None:
                sp.state, sp.installed, sp.running, sp.error, sp.error_code = "installed", True, True, None, None
                for column, value in found.items():
                    setattr(sp, column, value)
            else:
                sp.state, sp.error, sp.error_code = "error", error, code
                sp.installed = sp.running = intact
            history.record(
                tx,
                server_id,
                stage="service",
                source="panel",
                protocol=proto_id,
                transport=None,
                at=time.time(),
                result="changed" if error is None else "failure",
                reason="version",
            )
            await self._refresh_vendor_flags(tx, server_id, loaded.spec.vendor)
            now = sp.build_id or sp.image_version
        self.bus.publish(TOPIC_SERVER, server_id)
        log.info(
            "protocol update finished",
            server=server_id,
            proto=proto_id,
            previous=previous,
            now=now,
            ok=error is None,
            intact=intact,
        )

    async def _rebuild_awg(
        self, ssh: SshClient, awg: AwgProvisioner, server_id: str, server_ip: str, port: str
    ) -> dict[str, Any]:
        await awg.rebuild(ssh, server_ip, port)
        await self._reapply_held(ssh, awg, server_id)
        observed = None
        try:
            observed, _ = await awg.observe(ssh)
        except Exception as e:  # the rebuild itself succeeded; observation is best-effort
            log.warning("awg observe after rebuild failed", server=server_id, proto=awg.spec.id, error=str(e))
        return {"build_id": awg.build.id, "build_image": awg.build.image, "observed_image": observed}

    async def _rebuild_hysteria(
        self, ssh: SshClient, hysteria: HysteriaProvisioner, server_id: str, server_ip: str, port: str
    ) -> dict[str, Any]:
        """People who are paused or over the limit are simply not in the list of keys, which is carried over."""
        await hysteria.rebuild(ssh, server_ip, port)
        ports = await self._open_ports(ssh, hysteria, server_id, server_ip, port)
        await hysteria.check_ports(server_ip, port, ports)
        found: dict[str, Any] = {"material_encrypted": self._enc(hysteria.material.as_dict())}
        if version := await component_versions.read_running_version(ssh, hysteria.spec):
            found["image_version"] = version
        return found

    async def _reapply_held(self, ssh: SshClient, awg: AwgProvisioner, server_id: str) -> None:
        """Re-apply suspension (traffic limit) and manual pauses after a container was replaced.

        They are iptables rules in the network namespace of the container, which the new one does not have.
        """
        async with self.uow.query() as tx:
            held = [
                self.material_from_config(c)
                for c in await tx.session.scalars(
                    select(m.DeviceConfig).where(
                        m.DeviceConfig.server_id == server_id,
                        m.DeviceConfig.proto == awg.spec.label,
                        m.DeviceConfig.status.in_(("suspended", "paused")),
                        m.DeviceConfig.client_id.isnot(None),
                    )
                )
            ]
        for material in held:
            try:
                await awg.suspend_client(ssh, material)
            except Exception as e:  # sync re-asserts held clients on its next pass
                log.warning("awg re-suspend after rebuild failed", server=server_id, error=str(e))

    # ------------------------------------------------ remove / lifecycle ---

    async def remove_vendor(self, server: m.Server, vendor: str) -> None:
        """Снести контейнеры всех протоколов вендора (best-effort)."""
        await self._remove_containers(server, pc.VENDOR_PROTOS[vendor], vendor_cleanup=vendor)

    async def remove_protocol(self, server: m.Server, proto_id: str) -> None:
        """Снести контейнер ОДНОГО протокола (best-effort). Пиры уходят вместе с контейнером."""
        spec = pc.spec_by_id(proto_id)
        # для одно-протокольных вендоров (outline) снос протокола = снос вендора (чистим и состояние)
        cleanup = spec.vendor if pc.VENDOR_PROTOS[spec.vendor] == (proto_id,) else None
        await self._remove_containers(server, (proto_id,), vendor_cleanup=cleanup)

    async def _remove_containers(
        self, server: m.Server, proto_ids: tuple[str, ...], *, vendor_cleanup: str | None
    ) -> None:
        creds = self.creds(server)
        try:
            async with SshClient(creds) as ssh:
                for proto_id in proto_ids:
                    spec = pc.spec_by_id(proto_id)
                    await remove_container(ssh, {"$CONTAINER_NAME": spec.container})
                    if spec.kind == "hysteria2":
                        await ssh.run(templates.load_protocol(spec.script_folder, "close_ports.sh"))
                if vendor_cleanup == pc.VENDOR_OUTLINE:
                    # у Outline состояние (ключи) — на хостовом томе, а не в контейнере; чистим для
                    # честного reinstall. Заодно гасим watchtower (следит только за Outline-метками).
                    state_dir = pc.OUTLINE.outline_state_dir
                    await ssh.run("sudo docker rm -f watchtower 2>/dev/null || true")
                    await ssh.run(f"sudo rm -rf {state_dir} 2>/dev/null || true")
        except SshError as e:
            log.warning("container remove failed", server=server.id, protos=proto_ids, error=str(e))

    async def run_fix(self, server: m.Server, fix_id: str) -> None:
        """Выполнить идемпотентный фикс-скрипт по SSH перед авто-переустановкой.

        fix_id="reinstall" (или неизвестный) — пред-скрипт не нужен, чистит переустановка.
        Иначе гоняем scripts/<fix.script> и проверяем маркер успеха в объединённом выводе.
        """
        fx = FIXES.get(fix_id)
        if fx is None:  # reinstall-only
            return
        try:
            async with SshClient(self.creds(server)) as ssh:
                out = (await ssh.run_script(templates.load_shared(fx.script))).output
        except SshError as e:
            raise errors.from_ssh(e) from e
        if fx.ok_marker not in out:
            raise errors.make("internal", fx.fail_hint)

    async def lifecycle_vendor(self, server: m.Server, vendor: str, op: str) -> None:
        """op ∈ {start, stop} — docker start/stop контейнеров протоколов вендора.

        Толерантно к отсутствующим контейнерам (при пер-протокольной установке часть протоколов
        вендора может быть не установлена) — несуществующий контейнер не роняет операцию.
        """
        creds = self.creds(server)
        async with SshClient(creds) as ssh:
            for proto_id in pc.VENDOR_PROTOS[vendor]:
                spec = pc.spec_by_id(proto_id)
                await ssh.run(f"sudo docker {op} {spec.container} 2>/dev/null || true")

    async def lifecycle_protocol(self, server: m.Server, proto_id: str, op: str) -> None:
        """op ∈ {start, stop} — docker start/stop контейнера ОДНОГО протокола (свитчер).

        Контейнер должен существовать (вызывается только для installed-протокола), поэтому строго —
        сбой поднимаем наверх, чтобы UI показал ошибку.
        """
        spec = pc.spec_by_id(proto_id)
        creds = self.creds(server)
        async with SshClient(creds) as ssh:
            await ssh.run(f"sudo docker {op} {spec.container}")

    async def set_protocol_params(self, server: m.Server, sp: m.ServerProtocol, new_params: AwgParams) -> None:
        """Применить новые obfuscation-параметры к живому awg0.conf по SSH (syncconf сохраняет пиров)."""
        creds = self.creds(server)
        async with SshClient(creds) as ssh:
            prov = self.loaded_provisioner(sp)
            if not isinstance(prov, AwgProvisioner):
                raise errors.make("internal", "set_protocol_params вызван для не-AWG протокола")
            await prov.set_params(ssh, new_params)

    async def set_reality(self, server: m.Server, sp: m.ServerProtocol, *, short_id: str, sni: str) -> ServerMaterial:
        """Применить новые shortId/SNI к живому server.json по SSH + рестарт; вернуть обновлённый материал."""
        creds = self.creds(server)
        async with SshClient(creds) as ssh:
            prov = self.loaded_provisioner(sp)
            if not isinstance(prov, XrayProvisioner):
                raise errors.make("internal", "set_reality вызван для не-Xray протокола")
            return await prov.set_reality(ssh, short_id=short_id, sni=sni)

    async def set_chain(
        self,
        entry_server: m.Server,
        entry_sp: m.ServerProtocol,
        *,
        exit_host: str,
        exit_port: str,
        exit_material: ServerMaterial,
        exit_uuid: str,
        exit_network: str = "tcp",
        exit_path: str = "",
    ) -> None:
        """Мультихоп: направить outbound entry-контейнера на exit-сервер (vless+Reality) по SSH.

        `exit_uuid` — клиентский uuid, заведённый на exit через add_client: entry предъявляет его
        как обычный vless-клиент exit. Материал exit (pubkey/shortId/SNI) — из ServerProtocol exit.
        `exit_network`/`exit_path` — транспорт exit-протокола (tcp | xhttp+path), под него строится
        outbound entry (xray/xray_xhttp exit различаются транспортом).
        """
        prov = self.loaded_provisioner(entry_sp)
        if not isinstance(prov, XrayProvisioner):
            raise errors.make("internal", "set_chain вызван для не-Xray протокола")
        async with SshClient(self.creds(entry_server)) as ssh:
            await prov.set_outbound_chain(
                ssh,
                exit_host=exit_host,
                exit_port=exit_port,
                exit_public_key=exit_material.xray_public_key,
                exit_short_id=exit_material.short_id,
                exit_sni=exit_material.site or pc.XRAY_DEFAULT_SITE,
                exit_uuid=exit_uuid,
                exit_network=exit_network,
                exit_path=exit_path,
            )

    async def client_ids(self, server: m.Server, sp: m.ServerProtocol) -> set[str]:
        """Живые клиентские uuid протокола (для точечного снятия chain-клиента на нужном exit-контейнере)."""
        prov = self.loaded_provisioner(sp)
        if not isinstance(prov, XrayProvisioner):
            return set()
        async with SshClient(self.creds(server)) as ssh:
            return await prov.list_client_ids(ssh)

    async def clear_chain(self, entry_server: m.Server, entry_sp: m.ServerProtocol) -> None:
        """Снять мультихоп: вернуть outbound entry-контейнера к прямому freedom по SSH."""
        prov = self.loaded_provisioner(entry_sp)
        if not isinstance(prov, XrayProvisioner):
            raise errors.make("internal", "clear_chain вызван для не-Xray протокола")
        async with SshClient(self.creds(entry_server)) as ssh:
            await prov.clear_outbound_chain(ssh)

    async def check_server(self, server: m.Server) -> tuple[bool, int | None, dict[str, str]]:
        """Реальная проверка: (online, latency_ms, {container: port}) через docker ps по SSH."""
        creds = self.creds(server)
        started = time.monotonic()
        try:
            async with SshClient(creds, connect_timeout=self.settings.monitor_timeout) as ssh:
                running = await already_installed_containers(ssh)
        except (SshError, OSError) as e:
            log.info("server check offline", server=server.id, error=str(e))
            return False, None, {}
        else:
            latency = int((time.monotonic() - started) * 1000)
            return True, latency, running

    # ---------------------------------------------------- клиентские ops ---

    async def add_client(self, server: m.Server, sp: m.ServerProtocol, name: str) -> ClientMaterial:
        prov = self.loaded_provisioner(sp)
        async with SshClient(self.creds(server)) as ssh:
            return await prov.add_client(ssh, server.ip, sp.port, name)

    async def revoke_client(self, server: m.Server, sp: m.ServerProtocol, client_id: str) -> None:
        prov = self.loaded_provisioner(sp)
        async with SshClient(self.creds(server)) as ssh:
            await prov.revoke_client(ssh, client_id)

    def build_artifact(self, server: m.Server, sp: m.ServerProtocol, client: ClientMaterial) -> ConfigArtifact:
        prov = self.loaded_provisioner(sp)
        return prov.build_artifact(server_ip=server.ip, port=sp.port, server_name=server.name, client=client)

    # -------------------------------------------------- revoke / reconcile ---

    async def revoke_on_servers(self, refs: list[tuple[str, str, str]]) -> set[tuple[str, str, str]]:
        """Снять клиентов на серверах. Вернуть неподтверждённые операции. refs = [(server_id, proto_label, client_id)].

        Работает для любого provisioned-протокола (amnezia/openvpn) с непустым client_id;
        группируется по серверу (одна SSH-сессия на сервер). Провизионер выбирается по
        proto_label (spec_by_label). DB не трогаем — удаление строк DeviceConfig на совести вызывающего.
        """
        failed = set(refs)
        by_server: dict[str, list[tuple[str, str]]] = defaultdict(list)
        for server_id, proto_label, client_id in refs:
            if client_id:
                by_server[server_id].append((proto_label, client_id))

        for server_id, items in by_server.items():
            async with self.uow.query() as tx:
                server = await tx.servers.get(server_id)
                if not server:
                    continue
                if server.archived_at is not None:
                    # архивный сервер выключен: SSH не трогаем, клиенты на нём уйдут вместе с хостом
                    log.info("revoke: server archived, skipping ssh", server=server_id, clients=len(items))
                    continue
                if server.protection_mode != "normal":
                    # защита запрещает SSH: отзыв не выполнен, вызывающий записывает долг
                    log.info("revoke: server protected, skipping ssh", server=server_id, clients=len(items))
                    continue
                creds = self.creds(server)
                jobs: dict[str, tuple[Any, set[str]]] = {}
                for proto_label, client_id in items:
                    spec = pc.spec_by_label(proto_label)
                    if not spec:
                        continue
                    if proto_label not in jobs:
                        sp = await self._get_sp(tx, server_id, spec.id)
                        # installing/rebuilding: stays unconfirmed (ledger or retry), never reported done
                        if not sp or not sp.installed or not sp.material_encrypted or sp.state == "installing":
                            continue
                        jobs[proto_label] = (self.loaded_provisioner(sp), set())
                    jobs[proto_label][1].add(client_id)
            if not jobs:
                continue
            try:
                with client_operation(server_id, [obj.spec.id for obj, _ids in jobs.values()]):
                    failed -= await self._revoke_jobs(server_id, creds, jobs)
            except ProtocolBusy:
                log.info("revoke: container is being rebuilt", server=server_id)
            except SshError:
                log.warning("revoke: ssh unavailable", server=server_id)
            except DomainError as error:
                # защиту включили между планом и подключением: команда не ушла, отзыв не подтверждён
                if error.code != "SERVER_PROTECTED":
                    raise
                log.warning("revoke: server protected during revoke", server=server_id)
        return failed

    @staticmethod
    async def _revoke_jobs(server_id: str, creds: ServerCreds, jobs: dict[str, tuple[Any, set[str]]]) -> set[RevokeRef]:
        """Revoke clients of one server in one SSH session; return the confirmed refs."""
        done: set[RevokeRef] = set()
        async with SshClient(creds) as ssh:
            for label, (prov_obj, ids) in jobs.items():
                if isinstance(prov_obj, XrayProvisioner):
                    try:
                        await prov_obj.change_clients(ssh, ids, remove=True, revoke=True)
                        done.update((server_id, label, cid) for cid in ids)
                    except Exception:
                        log.warning("xray revoke unconfirmed", server=server_id, count=len(ids))
                    continue
                for cid in ids:
                    try:
                        await prov_obj.revoke_client(ssh, cid)
                        done.add((server_id, label, cid))
                    except Exception:
                        log.warning("revoke client failed", server=server_id)
        return done

    @staticmethod
    async def revoke_plan(
        tx: UowTransaction, user_ids: list[str], *, owner_id: str, server_ids: Iterable[str]
    ) -> list[tuple[str, str, str, str, str]]:
        """Configs the users lost access to: (config_id, user_id, server_id, proto_label, client_id).

        Only the acting owner's live servers in `server_ids` (those the operation changed) are
        planned, so one owner's operation never touches another owner's servers. Configs that
        sync already marked revoked hold no key on the server and are skipped.
        """
        from vpnhub.services.access import effective_access  # noqa: PLC0415 — локальный импорт: избегаем цикла

        scope = set(
            (
                await tx.session.scalars(
                    select(m.Server.id).where(
                        m.Server.id.in_(set(server_ids)),
                        m.Server.owner_user_id == owner_id,
                        m.Server.archived_at.is_(None),
                    )
                )
            ).all()
        )
        drop: list[tuple[str, str, str, str, str]] = []
        if not scope:
            return drop
        for user_id in sorted({uid for uid in user_ids if uid}):
            access, _ = await effective_access(tx, user_id)
            for device in await tx.devices.for_user(user_id):
                for cfg in device.configs:
                    if cfg.vpn_type not in PROVISIONED_VENDORS or not cfg.client_id or cfg.status == "revoked":
                        continue
                    if cfg.server_id not in scope:
                        continue
                    if cfg.vpn_type not in access.get(cfg.server_id, set()):
                        drop.append((cfg.id, user_id, cfg.server_id, cfg.proto or "", cfg.client_id))
        return drop

    async def reconcile_users(self, user_ids: list[str], *, owner_id: str, server_ids: Iterable[str]) -> list[dict]:
        """Отозвать ссылки Telegram и конфиги тех, кому серверы больше не открыты.

        Возвращает неподтверждённые отзывы по серверу и протоколу.
        """
        from vpnhub.services.telegram_proxy import TelegramProxyService  # noqa: PLC0415 — цикл через servers

        server_ids = list(server_ids)
        telegram = await TelegramProxyService(self.uow, self.settings, self.bus).reconcile(server_ids)
        return [*await self._reconcile_configs(user_ids, owner_id=owner_id, server_ids=server_ids), *telegram]

    async def _reconcile_configs(self, user_ids: list[str], *, owner_id: str, server_ids: Iterable[str]) -> list[dict]:
        """Собрать общий план отзыва по затронутым пользователям до открытия SSH.

        Сверяются только серверы владельца из `server_ids` (см. revoke_plan). Возвращает
        неподтверждённые отзывы по серверу и протоколу. На защищённом сервере SSH запрещён:
        конфиг удаляется в Hub, а ключ попадает в долг на отзыв (его снимет sync после снятия
        защиты). Если долг записать некуда или SSH на обычном сервере не подтвердил отзыв,
        конфиг остаётся для повторной попытки.
        """
        async with self.uow.query() as tx:
            drop = await self.revoke_plan(tx, user_ids, owner_id=owner_id, server_ids=server_ids)
        if not drop:
            return []
        failed = await self.revoke_on_servers([(sid, proto, cid) for _cfg, _uid, sid, proto, cid in drop])
        unconfirmed: dict[tuple[str, str, str], dict] = {}
        async with self.uow.transaction() as tx:
            sids = {sid for _cfg, _uid, sid, _proto, _cid in drop}
            servers = {s.id: s for s in (await tx.session.scalars(select(m.Server).where(m.Server.id.in_(sids)))).all()}
            protected = {sid for sid, s in servers.items() if s.protection_mode != "normal"}
            recorded = await record_pending_revoke(
                tx,
                [
                    (sid, proto, cid)
                    for _cfg, _uid, sid, proto, cid in drop
                    if (sid, proto, cid) in failed and sid in protected
                ],
            )
            for cfg_id, _uid, sid, proto, cid in drop:
                ref = (sid, proto, cid)
                if ref in failed:
                    reason = "protected" if ref in recorded else "unconfirmed"
                    server = servers.get(sid)
                    row = unconfirmed.setdefault(
                        (sid, proto, reason),
                        {
                            "serverId": sid,
                            "serverName": server.name if server else "",
                            "proto": proto,
                            "configs": 0,
                            "reason": reason,
                        },
                    )
                    row["configs"] += 1
                    if ref not in recorded:
                        continue
                obj = await tx.session.get(m.DeviceConfig, cfg_id)
                if obj is not None:
                    await tx.session.delete(obj)
        return sorted(unconfirmed.values(), key=lambda r: (r["serverName"], r["proto"], r["reason"]))

    # ---- suspend / resume по лимиту трафика (Этап 3b) ---------------------------

    def material_from_config(self, c: m.DeviceConfig) -> ClientMaterial:
        """Восстановить клиентский материал из DeviceConfig (с расшифровкой секрета)."""
        priv = decrypt_secret(self.settings.secret_key, c.client_secret_encrypted) if c.client_secret_encrypted else ""
        return ClientMaterial(
            client_id=c.client_id or "",
            client_private_key=priv,
            client_public_key=c.client_public_key or "",
            client_ip=c.client_ip or "",
        )

    async def _apply_client_state(self, refs: list[tuple[str, str, ClientMaterial]], *, suspend: bool) -> set[str]:
        """suspend/resume клиентов на серверах (best-effort, одна SSH-сессия на сервер).

        refs = [(server_id, proto_label, material)]. Возвращает множество client_id, для которых
        операция реально применилась (SSH прошёл) — вызывающий по нему обновляет статус в БД.
        """
        by_server: dict[str, list[tuple[str, ClientMaterial]]] = defaultdict(list)
        for server_id, proto_label, mat in refs:
            if mat.client_id:
                by_server[server_id].append((proto_label, mat))
        done: set[str] = set()
        for server_id, items in by_server.items():
            async with self.uow.query() as tx:
                server = await tx.servers.get(server_id)
                if not server or server.archived_at is not None:  # архивный: SSH не трогаем
                    continue
                creds = self.creds(server)
                jobs: dict[str, tuple[Any, list[ClientMaterial]]] = {}
                for proto_label, mat in items:
                    spec = pc.spec_by_label(proto_label)
                    if not spec:
                        continue
                    if spec.id not in jobs:
                        sp = await self._get_sp(tx, server_id, spec.id)
                        # a rebuild would undo the change; the caller keeps the old status and retries
                        if not sp or not sp.installed or not sp.material_encrypted or sp.state == "installing":
                            continue
                        jobs[spec.id] = (self.loaded_provisioner(sp), [])
                    jobs[spec.id][1].append(mat)
            if not jobs:
                continue
            op = "suspend" if suspend else "resume"
            try:
                with client_operation(server_id, jobs):
                    done |= await self._client_state_jobs(server_id, creds, jobs, suspend=suspend)
            except ProtocolBusy:  # the caller keeps the old status and retries
                log.info(f"{op}: container is being rebuilt", server=server_id)
            except SshError:
                log.warning(f"{op}: ssh unavailable", server=server_id)
        return done

    @staticmethod
    async def _client_state_jobs(
        server_id: str, creds: ServerCreds, jobs: dict[str, tuple[Any, list[ClientMaterial]]], *, suspend: bool
    ) -> set[str]:
        """Suspend or resume clients of one server in one SSH session; return the applied client ids."""
        op = "suspend" if suspend else "resume"
        done: set[str] = set()
        async with SshClient(creds) as ssh:
            for prov_obj, materials in jobs.values():
                if isinstance(prov_obj, XrayProvisioner):
                    ids = {m.client_id for m in materials}
                    try:
                        await prov_obj.change_clients(ssh, ids, remove=suspend)
                        done.update(ids)
                    except Exception:
                        log.warning(f"xray {op} failed", server=server_id, count=len(ids))
                    continue
                for mat in materials:
                    try:
                        if suspend:
                            await prov_obj.suspend_client(ssh, mat)
                        else:
                            await prov_obj.resume_client(ssh, mat)
                        done.add(mat.client_id)
                    except Exception:
                        log.warning(f"{op} client failed", server=server_id)
        return done

    async def suspend_configs(self, refs: list[tuple[str, str, ClientMaterial]]) -> set[str]:
        return await self._apply_client_state(refs, suspend=True)

    async def resume_configs(self, refs: list[tuple[str, str, ClientMaterial]]) -> set[str]:
        return await self._apply_client_state(refs, suspend=False)
