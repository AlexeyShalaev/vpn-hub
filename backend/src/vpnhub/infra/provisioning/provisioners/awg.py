"""Провизионер AmneziaWG (Awg2) и AmneziaWG Legacy (Awg) — порт WireguardConfigurator.

Один класс на оба варианта: различия (интерфейс awg0/wg0, бинарники awg/wg, наличие S3/S4)
инкапсулированы в ProtoSpec/AwgParams.
"""

from __future__ import annotations

import asyncio
import contextlib
import posixpath
import re
import shlex
from typing import Any
from weakref import WeakValueDictionary

from vpnhub.infra.provisioning import awg_builds, core_config, errors, ipalloc, keys, script_runner, templates, vpn_uri
from vpnhub.infra.provisioning import constants as c
from vpnhub.infra.provisioning.awg_builds import AwgBuild
from vpnhub.infra.provisioning.awg_params import AwgParams, rewrite_interface_params
from vpnhub.infra.provisioning.awg_params import generate as gen_params
from vpnhub.infra.provisioning.provisioners import base
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ConfigArtifact, ServerMaterial
from vpnhub.infra.provisioning.ssh import SshClient, SshError, SshResult

_PEER_KEY_RE = re.compile(r"PublicKey\s*=\s*(\S+)")
# a section header glued to the end of the previous line: "AllowedIPs = 10.8.1.3/32[Peer]"
# `I2 =` with nothing after it: AmneziaVPN writes such lines itself and reads them, awg-quick refuses the whole file
_EMPTY_FIELD_RE = re.compile(r"^\w+[ \t]*=[ \t]*\n", re.MULTILINE)
_GLUED_HEADER_RE = re.compile(r"(?<=\S)\[(Interface|Peer)\]")
_MACHINE_RE = re.compile(r"[A-Za-z0-9_.-]{1,32}")
# Hub runs one process. Changes to one server config are read-modify-write of the whole file: two
# configs issued at once would otherwise drop each other's peer (or, appended, get the same IP).
_CONF_LOCKS: WeakValueDictionary[str, asyncio.Lock] = WeakValueDictionary()


def _peer_keys(conf: str) -> set[str]:
    return {m.group(1) for m in _PEER_KEY_RE.finditer(conf)}


def _normalized(conf: str) -> str:
    """Every section header on its own line, one newline at the end.

    The config is read stripped (SshClient.read_container_text), and older Hub versions wrote it
    back like that: the next appended [Peer] was glued to the last line
    (`AllowedIPs = 10.8.1.3/32[Peer]`). `syncconf` rejects such a file, so from then on no change
    reached the live interface. Rewriting the file from this form repairs it.
    """
    return _GLUED_HEADER_RE.sub(r"\n\n[\1]", conf).rstrip("\n") + "\n"


def _without_peer(conf: str, client_id: str) -> str:
    """Server config without the [Peer] section whose PublicKey is exactly `client_id`.

    Sections are split by "[" like Amnezia's usersController, but only a [Peer] with that exact key
    is dropped (a substring match could drop [Interface] or another peer).
    """
    sections = ("[" + p for p in conf.split("[") if p.strip())
    return "".join(s for s in sections if not (s.startswith("[Peer]") and _peer_keys(s) == {client_id}))


def _detail(res: SshResult) -> str:
    out = f"{res.stderr} {res.stdout}".strip()
    return f"exit {res.exit_status}: {out[:300]}" if out else f"exit {res.exit_status}"


class AwgProvisioner:
    def __init__(
        self,
        spec: c.ProtoSpec,
        params: AwgParams | None = None,
        material: ServerMaterial | None = None,
        build: AwgBuild | None = None,
    ):
        self.spec = spec
        self._params = params
        self._material = material
        self.build = build or awg_builds.default(spec.id)
        if self.build.proto != spec.id:
            raise ValueError(f"AwgProvisioner: build {self.build.id} is not for {spec.id}")

    # ---- доступ к состоянию ----

    @property
    def params(self) -> AwgParams:
        if self._params is None:
            raise ValueError("AwgProvisioner: не заданы obfuscation-параметры")
        return self._params

    @property
    def material(self) -> ServerMaterial:
        if self._material is None:
            raise ValueError("AwgProvisioner: не задан серверный материал (pubkey/psk)")
        return self._material

    @staticmethod
    def new_params(is_awg2: bool) -> AwgParams:
        return gen_params(is_awg2=is_awg2)

    # ---- переменные скриптов ----

    def install_vars(self, server_ip: str, port: str, platform: str = "") -> dict[str, str]:
        variables = {
            "$REMOTE_HOST": server_ip,
            "$CONTAINER_NAME": self.spec.container,
            "$DOCKERFILE_FOLDER": f"/opt/amnezia/{self.spec.container}",
            "$SERVER_IP_ADDRESS": server_ip,
            "$PRIMARY_SERVER_DNS": c.SERVER_PRIMARY_DNS,
            "$SECONDARY_SERVER_DNS": c.SERVER_SECONDARY_DNS,
            "$AWG_SERVER_PORT": port or self.spec.default_port,
            # Dockerfile FROM/LABEL come from the build manifest (awg_builds)
            "$AWG_BASE_IMAGE": self.build.image,
            "$AWG_BASE_NAME": f"{self.build.repo}:{self.build.tag}",
            "$AWG_BASE_DIGEST": self.build.index_digest,
            "$AWG_BUILD_ID": self.build.id,
            "$DOCKER_PLATFORM_FLAG": f"--platform {platform}" if platform else "",
        }
        variables.update(self.params.script_vars())
        return variables

    # ---- install ----

    async def preflight(self, ssh: SshClient) -> str:
        """Host architecture → Docker platform of the build; fail before any pull if there is none."""
        try:
            res = await ssh.run("uname -m")
        except SshError as e:
            raise errors.from_ssh(e) from e
        machine = res.stdout.strip()
        if not machine:  # not an unknown architecture: the command did not run at all
            said = " ".join(res.stderr.split())[-200:]
            raise errors.make("ssh", f"сервер не выполняет команды ({said})" if said else "сервер не выполняет команды")
        platform = awg_builds.platform_for(machine)
        if platform is None or platform not in self.build.platform_names:
            shown = machine if _MACHINE_RE.fullmatch(machine) else "?"
            raise errors.make(
                "awg_arch_unsupported", f"{shown}; {self.build.tag}: {', '.join(self.build.platform_names)}"
            )
        return platform

    async def install(self, ssh: SshClient, server_ip: str, port: str) -> ServerMaterial:
        platform = await self.preflight(ssh)
        variables = self.install_vars(server_ip, port, platform)
        await script_runner.setup_container(ssh, self.spec, variables)
        server_pub = await ssh.read_container_text(self.spec.container, self.spec.server_pubkey_path)
        psk = await ssh.read_container_text(self.spec.container, self.spec.server_psk_path)
        self._material = ServerMaterial(server_public_key=server_pub, psk=psk)
        return self._material

    async def rebuild(self, ssh: SshClient, server_ip: str, port: str) -> None:
        """Rebuild the container from self.build keeping keys, peers and obfuscation params.

        Order: checks → build the new image (the old container keeps serving) → copy the state
        directory (server keys, awg0.conf with peers, clientsTable) to the host and read the peer set
        right before the swap → replace the container and copy the state back → compare peers and
        the server key. The host copy is deleted only after that check passes. Client operations on
        the protocol are refused while it is being rebuilt (state "installing"), so the copy taken
        right before the swap is current. Every failure is a RebuildError with an honest `intact`.
        """
        container, conf_path = self.spec.container, self.spec.server_config_path
        state_dir = posixpath.dirname(conf_path)
        backup = f"/opt/amnezia/{container}-hub-restore"
        fail = script_runner.RebuildError
        try:
            platform = await self.preflight(ssh)
            conf = await ssh.read_container_text(container, conf_path)
            AwgParams.from_server_conf(conf, self.spec.is_awg2)  # refuses 3.1 fields before anything changes
            variables = self.install_vars(server_ip, port, platform)
        except Exception as e:
            raise script_runner.rebuild_error(e, intact=True) from e
        if "[Interface]" not in conf:
            raise fail(errors.make("awg_backup_failed", "server config is not readable"), intact=True)
        if _GLUED_HEADER_RE.search(conf):
            # the new container brings the interface up from this file; a glued one would not come up.
            # Only the file changes: the running interface is not touched.
            try:
                await self._write_conf(ssh, conf)
            except Exception as e:
                raise script_runner.rebuild_error(e, intact=True) from e
        old_image = await script_runner.build_replacement(ssh, self.spec, variables, backup)
        await script_runner.backup_state(ssh, self.spec, state_dir, backup)
        try:
            peers = _peer_keys(await ssh.read_container_text(container, conf_path))
        except Exception as e:
            raise script_runner.rebuild_error(e, intact=True) from e
        await script_runner.swap_container(ssh, self.spec, variables, state_dir, backup)
        try:
            restored = await ssh.read_container_text(container, conf_path)
            server_pub = await ssh.read_container_text(container, self.spec.server_pubkey_path)
        except Exception as e:
            raise script_runner.rebuild_error(e, intact=False) from e
        same_peers = "[Interface]" in restored and _peer_keys(restored) == peers
        if not same_peers or server_pub != self.material.server_public_key:
            raise fail(errors.make("awg_restore_mismatch", backup), intact=False)
        # the rebuild is verified; a copy left behind only blocks the next rebuild with a clear message
        with contextlib.suppress(SshError):
            await script_runner.drop_image(ssh, old_image)
            await script_runner.drop_backup(ssh, backup)

    async def observe(self, ssh: SshClient) -> tuple[str | None, bool | None]:
        """(base image `repo@sha256:…` or None, 3.1 fields in the live config). Read-only.

        The second value is None when the config could not be read (an empty read is a failed
        `docker exec`, not a config without 3.1 fields).
        """
        res = await ssh.run(awg_builds.observe_command(self.spec.container, self.spec.id))
        image = awg_builds.parse_observation(res.stdout)
        conf = await ssh.read_container_text(self.spec.container, self.spec.server_config_path)
        if "[Interface]" not in conf:
            return image, None
        try:
            AwgParams.from_server_conf(conf, self.spec.is_awg2)
        except errors.ProvisioningError as e:
            return image, True if e.code == "awg_unsupported" else None
        return image, False

    # ---- clients ----

    async def add_client(self, ssh: SshClient, server_ip: str, port: str, name: str) -> ClientMaterial:
        """Add a peer to the config file and the live interface; fail unless both have it.

        A peer that reached the file but not the live interface would only start working after a
        container restart, so the config is not handed out: the section is removed again.
        """
        async with self._conf_lock(ssh):
            return await self._add_client(ssh, name)

    async def _add_client(self, ssh: SshClient, name: str) -> ClientMaterial:
        priv, pub = keys.gen_wg_keypair()
        server_conf = await self._read_conf(ssh)
        client_ip = ipalloc.next_client_ip(server_conf, self.params.subnet_address)

        peer = f"[Peer]\nPublicKey = {pub}\nPresharedKey = {self.material.psk}\nAllowedIPs = {client_ip}/32\n"
        # the whole file is written (not appended): a glued file is repaired and the new section
        # always starts on its own line
        await self._write_conf(ssh, f"{server_conf}\n{peer}")
        try:
            await self._apply_new_peer(ssh, pub)
        except Exception:
            with contextlib.suppress(Exception):  # best effort: do not leave a peer nobody owns
                await self._write_conf(ssh, _without_peer(await self._read_conf(ssh), pub))
                await self._syncconf(ssh)
            raise
        await base.append_client_row(ssh, self.spec, pub, name)
        return ClientMaterial(client_id=pub, client_private_key=priv, client_public_key=pub, client_ip=client_ip)

    async def _apply_new_peer(self, ssh: SshClient, pub: str) -> None:
        if pub not in _peer_keys(await self._read_conf(ssh)):
            raise errors.make("awg_apply_failed", f"{self.spec.server_config_path} was not updated")
        await self._syncconf(ssh)
        if pub not in await self.runtime_peer_ids(ssh):
            raise errors.make("awg_apply_failed", f"the new peer is missing from {self.spec.interface}")

    async def revoke_client(self, ssh: SshClient, client_id: str) -> None:
        """Remove a peer from the config file and the live interface; fail unless both lost it.

        The live interface is checked too: a peer removed only from the file keeps working until
        the container restarts, while the Hub would already report the key as revoked. Revoking a
        peer that is already gone is a no-op, so retries are safe.
        """
        if not client_id:
            raise errors.make("internal", "empty client id")
        async with self._conf_lock(ssh):
            await self._revoke_client(ssh, client_id)

    async def _revoke_client(self, ssh: SshClient, client_id: str) -> None:
        conf = await self._read_conf(ssh)
        if client_id in _peer_keys(conf):
            await self._write_conf(ssh, _without_peer(conf, client_id))
            if client_id in _peer_keys(await self._read_conf(ssh)):
                raise errors.make("awg_apply_failed", f"{self.spec.server_config_path} was not updated")
        sync_error: errors.ProvisioningError | None = None
        try:
            await self._syncconf(ssh)
        except errors.ProvisioningError as e:  # the direct removal below may still drop the peer
            sync_error = e
        if client_id in await self.runtime_peer_ids(ssh):
            b, iface = self.spec.bin, self.spec.interface
            res = await ssh.run(
                f"sudo docker exec -i {self.spec.container} {b} set {iface} peer {shlex.quote(client_id)} remove"
            )
            if client_id in await self.runtime_peer_ids(ssh):
                detail = str(sync_error) if sync_error else _detail(res)
                raise errors.make("awg_apply_failed", f"the peer is still active on {iface} ({detail})")
        await base.remove_client_row(ssh, self.spec, client_id)

    # ---- suspend / resume (лимит трафика, Этап 3b) ----
    #
    # ПИР НЕ ТРОГАЕМ: удаление [Peer] освободило бы IP-слот (ipalloc берёт последний AllowedIPs+1 —
    # порядок важен) и на resume мог бы возникнуть конфликт по IP. Вместо этого режем трафик клиента
    # через iptables DROP его /32 в обе стороны (FORWARD). Материал и конфиг остаются целыми, resume
    # снимает правило — клиент продолжает работать тем же конфигом.
    #
    # ВАЖНО: правила ставим ВНУТРИ netns контейнера (docker exec), а НЕ на хосте — интерфейс awg0/wg0
    # и подсеть 10.8.x.x живут в сетевом namespace контейнера (bridge, не --net host), декапсулированный
    # клиентский пакет (src 10.8.x.x) форвардится и SNAT-ится внутри контейнера до выхода на хост.

    @staticmethod
    def _fw_rules(client_ip: str) -> list[str]:
        return [f"FORWARD -s {client_ip}/32 -j DROP", f"FORWARD -d {client_ip}/32 -j DROP"]

    def _ipt(self, args: str) -> str:
        return f"sudo docker exec {self.spec.container} iptables {args}"

    async def suspend_client(self, ssh: SshClient, material: ClientMaterial) -> None:
        ip = (material.client_ip or "").strip()
        if not ip:
            return
        for rule in self._fw_rules(ip):
            # идемпотентно: добавить, только если такого правила ещё нет (в netns контейнера)
            res = await ssh.run(f"{self._ipt(f'-C {rule}')} 2>/dev/null || {self._ipt(f'-I {rule}')}")
            if res.exit_status != 0:  # an unapplied rule is not a suspension: the client keeps its traffic
                raise errors.make("awg_apply_failed", f"iptables {rule} ({_detail(res)})")

    async def resume_client(self, ssh: SshClient, material: ClientMaterial) -> None:
        ip = (material.client_ip or "").strip()
        if not ip:
            return
        for rule in self._fw_rules(ip):
            # снять правило, пока оно есть (на случай дублей — в цикле); отсутствие правила не ошибка
            await ssh.run(f"while {self._ipt(f'-C {rule}')} 2>/dev/null; do {self._ipt(f'-D {rule}')}; done; true")

    async def set_params(self, ssh: SshClient, new_params: AwgParams) -> None:
        """Переписать obfuscation-строки в живом [Interface] awg0.conf и применить (syncconf).

        Пиры ([Peer]) сохраняются — простой ~секунды. После вызова self._params — новые.
        """
        async with self._conf_lock(ssh):
            conf = await self._read_conf(ssh)
            await self._write_conf(ssh, rewrite_interface_params(conf, new_params, self.spec.is_awg2))
            try:
                await self._syncconf(ssh)
            except (errors.ProvisioningError, SshError):
                # the caller keeps the old params in the DB: the file must not carry params no client has
                with contextlib.suppress(Exception):
                    await self._write_conf(ssh, conf)
                raise
        self._params = new_params

    def _conf_lock(self, ssh: SshClient) -> asyncio.Lock:
        key = f"{ssh.creds.host}:{ssh.creds.port}/{self.spec.container}"
        return _CONF_LOCKS.setdefault(key, asyncio.Lock())

    async def _read_conf(self, ssh: SshClient) -> str:
        """The server config, normalized (see _normalized). An empty read is a failed `docker exec`,
        never an empty config: writing a config built from it back would drop the interface key and
        every peer."""
        conf = await ssh.read_container_text(self.spec.container, self.spec.server_config_path)
        if "[Interface]" not in conf:
            raise errors.make("internal", f"{self.spec.id}: не удалось прочитать server config")
        return _normalized(conf)

    async def _write_conf(self, ssh: SshClient, conf: str) -> None:
        await ssh.upload_to_container(
            self.spec.container, _normalized(conf), self.spec.server_config_path, append=False
        )

    async def _syncconf(self, ssh: SshClient) -> None:
        """Apply the config file to the live interface; a non-zero exit is an error, not a success."""
        b, iface, path = self.spec.bin, self.spec.interface, self.spec.server_config_path
        res = await ssh.run(
            f"sudo docker exec -i {self.spec.container} bash -c '{b} syncconf {iface} <({b}-quick strip {path})'"
        )
        if res.exit_status != 0:
            raise errors.make("awg_apply_failed", f"{b} syncconf {iface} ({_detail(res)})")

    async def runtime_peer_ids(self, ssh: SshClient) -> set[str]:
        """Public keys of the peers on the live interface (`{bin} show {iface} peers`)."""
        res = await ssh.run(
            f"sudo docker exec -i {self.spec.container} {self.spec.bin} show {self.spec.interface} peers"
        )
        if res.exit_status != 0:
            raise errors.make(
                "internal", f"{self.spec.id}: {self.spec.bin} show {self.spec.interface} ({_detail(res)})"
            )
        return {line.strip() for line in res.stdout.splitlines() if line.strip()}

    async def list_clients(self, ssh: SshClient) -> list[dict]:
        return await base.read_clients_table(ssh, self.spec)

    async def list_peer_ids(self, ssh: SshClient) -> set[str]:
        """Peers on the server: every PublicKey in the config file plus every peer on the live interface.

        A peer only in the file connects after the next restart; a peer only on the live interface
        (the file was edited but not applied) connects right now. Both count as present, so a
        config is never marked revoked while its key still works and a revoke debt is not settled
        for a peer that is still live (plan_drain).

        Like openvpn.list_client_ids, an empty or failed answer is NOT "no peers": the config
        always has an [Interface] section, and `{bin} show` must succeed. Either failure raises,
        so sync sets readable=False and neither revokes nor settles the debt blindly.
        """
        in_file, live = await self.peer_sets(ssh)
        return in_file | live

    async def peer_sets(self, ssh: SshClient) -> tuple[set[str], set[str]]:
        """(keys in the config file, keys on the live interface). See list_peer_ids for failures."""
        return _peer_keys(await self._read_conf(ssh)), await self.runtime_peer_ids(ssh)

    async def adopt(self, ssh: SshClient) -> tuple[ServerMaterial, AwgParams]:
        """Считать материал и параметры уже установленного (в т.ч. внешним клиентом) контейнера."""
        pub = await ssh.read_container_text(self.spec.container, self.spec.server_pubkey_path)
        psk = await ssh.read_container_text(self.spec.container, self.spec.server_psk_path)
        conf = await ssh.read_container_text(self.spec.container, self.spec.server_config_path)
        params = AwgParams.from_server_conf(conf, self.spec.is_awg2)
        return ServerMaterial(server_public_key=pub, psk=psk), params

    async def status(self, ssh: SshClient) -> bool:
        res = await ssh.run(f"sudo docker inspect -f '{{{{.State.Running}}}}' {self.spec.container}")
        return "true" in res.stdout.lower()

    # ---- сборка артефактов (чистая, без SSH) ----

    def _render_conf(self, server_ip: str, port: str, client: ClientMaterial) -> str:
        """Клиентский WireGuard .conf (подстановка template.conf) — общий для artifact и bundle-контейнера."""
        conf_vars = {
            "$WIREGUARD_CLIENT_IP": client.client_ip,
            "$WIREGUARD_CLIENT_PRIVATE_KEY": client.client_private_key,
            "$WIREGUARD_SERVER_PUBLIC_KEY": self.material.server_public_key,
            "$WIREGUARD_PSK": self.material.psk,
            "$PRIMARY_DNS": c.CLIENT_PRIMARY_DNS,
            "$SECONDARY_DNS": c.CLIENT_SECONDARY_DNS,
            "$SERVER_IP_ADDRESS": server_ip,
            "$AWG_SERVER_PORT": port or self.spec.default_port,
        }
        conf_vars.update(self.params.script_vars())
        return templates.replace_vars(templates.load_protocol(self.spec.script_folder, "template.conf"), conf_vars)

    def build_container(self, *, server_ip: str, port: str, server_name: str, client: ClientMaterial) -> dict:
        """Элемент containers[] для мульти-протокольного vpn:// (без SSH). server_name не нужен (общий на бандл)."""
        conf_text = self._render_conf(server_ip, port, client)
        return vpn_uri.build_awg_container(
            container=self.spec.container,
            is_awg2=self.spec.is_awg2,
            server_ip=server_ip,
            port=port or self.spec.default_port,
            params=self.params,
            conf_text=conf_text,
            client_ip=client.client_ip,
            client_priv_key=client.client_private_key,
            client_pub_key=client.client_public_key,
            server_pub_key=self.material.server_public_key,
            psk=self.material.psk,
        )

    def build_core(self, *, server_ip: str, port: str, client: ClientMaterial) -> dict[str, Any]:
        return core_config.wireguard(
            server=server_ip,
            port=port or self.spec.default_port,
            client_ip=client.client_ip,
            private_key=client.client_private_key,
            public_key=self.material.server_public_key,
            psk=self.material.psk,
            params=self.params.config_json(self.spec.is_awg2),
        )

    def build_artifact(self, *, server_ip: str, port: str, server_name: str, client: ClientMaterial) -> ConfigArtifact:
        conf_text = self._render_conf(server_ip, port, client)
        native = vpn_uri.build_awg_native_config(
            container=self.spec.container,
            is_awg2=self.spec.is_awg2,
            server_ip=server_ip,
            server_name=server_name,
            port=port or self.spec.default_port,
            params=self.params,
            conf_text=conf_text,
            client_ip=client.client_ip,
            client_priv_key=client.client_private_key,
            client_pub_key=client.client_public_key,
            server_pub_key=self.material.server_public_key,
            psk=self.material.psk,
        )
        return ConfigArtifact(
            conf_text=_EMPTY_FIELD_RE.sub("", conf_text),
            vpn_url=vpn_uri.encode_vpn_url(native),
            filename=f"{server_name or 'server'}-{self.spec.id}.conf",
            hint="Импортируйте .conf в AmneziaWG/WireGuard или откройте vpn:// в AmneziaVPN → «+» → из буфера.",
        )
