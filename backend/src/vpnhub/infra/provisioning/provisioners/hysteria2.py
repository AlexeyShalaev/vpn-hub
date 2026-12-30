"""Провизионер Hysteria2 (apernet/hysteria server).

Особенности vs xray/awg:
- Установка — контейнерная (setup_container), как у amnezia-* протоколов: контейнер
  amnezia-hysteria2 с QUIC-сервером, self-signed сертом, salamander-обфускацией и masquerade.
- Членство — НЕ clientsTable как источник правды, а файл токенов
  /opt/amnezia/hysteria2/users (строки "<client_id> <password>"). auth.type=command грепает
  его на каждое подключение, поэтому add/revoke = правка файла БЕЗ рестарта демона
  (как revoke у openvpn через crl — активные сессии не роняются).
- clientId — случайный [A-Za-z0-9]{32} (лежит в DeviceConfig.client_id, по нему revoke);
  секрет-пароль (в ClientMaterial.client_private_key, шифруется панелью) уходит в
  hysteria2://-ссылку. Разведены, чтобы секрет не лежал в открытом client_id.
- Запасные порты (port hopping): правило на хосте ведёт диапазон UDP на порт контейнера
  (scripts/hysteria2/open_ports.sh). Выдаём диапазон, только когда хаб сам достучался до него снаружи.
"""

from __future__ import annotations

import contextlib
import re
import secrets
from dataclasses import replace
from typing import Any

from vpnhub.infra import hysteria_probe
from vpnhub.infra.onlinestats import parse_hysteria_online
from vpnhub.infra.provisioning import constants as c
from vpnhub.infra.provisioning import core_config, errors, keys, script_runner, templates, vpn_uri
from vpnhub.infra.provisioning.provisioners import base
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial, ConfigArtifact, ServerMaterial
from vpnhub.infra.provisioning.ssh import SshClient, SshError

# client_id/пароль генерим сами из [A-Za-z0-9]; валидируем перед подстановкой в файл/фильтрацию.
_ID_RE = re.compile(r"[A-Za-z0-9]+")

# traffic-stats API Hysteria2: слушает только на localhost, доступ по секрету в Authorization.
_STATS_LISTEN = "127.0.0.1:9999"
# awk: вытащить secret из уже настроенного блока trafficStats: (для перечитывания при повторном enable).
# $2 экранирован (\\$2): команда идёт в `sh -c "..."`, и без экранирования внешний host-шелл
# раскроет $2 в пустоту ДО awk — секрет не прочитается ("unauthorized" при запросе /online).
_READ_SECRET_AWK = "awk '/^trafficStats:/{f=1} f&&/secret:/{print \\$2; exit}'"
# hex-секрет валидируем перед подстановкой в Authorization-заголовок (anti-injection).
_HEX_RE = re.compile(r"[0-9a-fA-F]+")
# what open_ports.sh and check_ports.sh print last
_PORTS_RE = re.compile(r"^HUB_PORTS=(none|\d{4,5}-\d{4,5})\s*$", re.MULTILINE)
# a daemon that does not accept its settings ends at once, but the container goes on without it
_ALIVE = "sleep 3; pidof hysteria >/dev/null && echo HUB_ALIVE"


class HysteriaProvisioner:
    def __init__(self, spec: c.ProtoSpec, material: ServerMaterial | None = None):
        self.spec = spec
        self._material = material

    @property
    def material(self) -> ServerMaterial:
        if self._material is None:
            raise ValueError("HysteriaProvisioner: не задан серверный материал (obfs/cert)")
        return self._material

    @staticmethod
    def _check_id(cid: str) -> str:
        if not cid or not _ID_RE.fullmatch(cid):
            raise errors.make("internal", f"недопустимый clientId Hysteria2: {cid!r}")
        return cid

    # ---- переменные скриптов ----

    def install_vars(self, server_ip: str, port: str) -> dict[str, str]:
        return {
            "$CONTAINER_NAME": self.spec.container,
            "$DOCKERFILE_FOLDER": f"/opt/amnezia/{self.spec.container}",
            "$SERVER_IP_ADDRESS": server_ip,
            "$HYSTERIA_PORT": port or self.spec.default_port,
            "$HYSTERIA_IP": c.HYSTERIA2_ADDRESS,
            "$HYSTERIA_SNI": self.spec.hysteria_sni,
        }

    # ---- install ----

    async def install(self, ssh: SshClient, server_ip: str, port: str) -> ServerMaterial:
        variables = self.install_vars(server_ip, port)
        await script_runner.setup_container(ssh, self.spec, variables)
        obfs = (await ssh.read_container_text(self.spec.container, self.spec.hysteria_obfs_file)).strip()
        cert_sha = (await ssh.read_container_text(self.spec.container, self.spec.hysteria_cert_sha_file)).strip()
        self._material = ServerMaterial(
            hysteria_obfs_password=obfs, hysteria_cert_sha256=cert_sha, site=self.spec.hysteria_sni
        )
        return self._material

    async def rebuild(self, ssh: SshClient, server_ip: str, port: str) -> None:
        """Replace the container with one of the current version. People's keys, the certificate, the password of
        the obfuscation and the statistics stay: they all live in one directory, which is carried over.

        The old container serves until the new image is ready. If the new one does not work with the old state,
        the old image is started again. Every failure is a RebuildError with an honest `intact`.
        """
        container, state_dir = self.spec.container, c.HYSTERIA2_STATE_DIR
        backup = f"/opt/amnezia/{container}-hub-restore"
        variables = self.install_vars(server_ip, port)
        try:
            await self._readable_state(ssh)
            await script_runner.prepare_host(ssh, variables)
        except Exception as e:
            raise script_runner.rebuild_error(e, intact=True) from e
        old_image = await script_runner.build_replacement(ssh, self.spec, variables, backup)
        try:
            before = await self._readable_state(ssh)
        except Exception as e:
            raise script_runner.rebuild_error(e, intact=True) from e
        await script_runner.backup_state(ssh, self.spec, state_dir, backup)
        try:
            await script_runner.swap_container(ssh, self.spec, variables, state_dir, backup)
            await self._require_same(ssh, before, backup)
        except Exception as e:
            failure = script_runner.rebuild_error(e, intact=False)
            try:
                await script_runner.tag_image(ssh, self.spec, old_image)
                await script_runner.swap_container(ssh, self.spec, variables, state_dir, backup)
                await self._require_same(ssh, before, backup)
            except Exception as again:  # the copy stays on the server: it is the only one now
                raise failure from again
            with contextlib.suppress(SshError):
                await script_runner.drop_backup(ssh, backup)
            raise script_runner.RebuildError(
                errors.ProvisioningError(failure.code, failure.message), intact=True
            ) from e
        # the update is done; a copy left behind only blocks the next one with a clear message
        with contextlib.suppress(SshError):
            await script_runner.drop_image(ssh, old_image)
            await script_runner.drop_backup(ssh, backup)

    async def _state(self, ssh: SshClient) -> tuple[str, ...]:
        """Everything that people's settings depend on: the settings, the keys, the obfuscation, the certificate."""
        s = self.spec
        paths = (s.hysteria_config_path, s.hysteria_users_path, s.hysteria_obfs_file, s.hysteria_cert_sha_file)
        return tuple([await ssh.read_container_text(s.container, path) for path in paths])

    async def _readable_state(self, ssh: SshClient) -> tuple[str, ...]:
        config, users, obfs, certificate = await self._state(ssh)
        if "listen:" not in config or not obfs or not certificate:  # a failed read comes back empty
            raise errors.make("rebuild_backup_failed", "config.yaml, obfs.key, cert_sha256.key")
        return config, users, obfs, certificate

    async def _require_same(self, ssh: SshClient, before: tuple[str, ...], backup: str) -> None:
        if await self._state(ssh) != before:
            raise errors.make("rebuild_restore_mismatch", backup)
        if "HUB_ALIVE" not in (await ssh.container_exec(self.spec.container, f"sh -c '{_ALIVE}'")).stdout:
            raise errors.make("rebuild_not_started")

    # ---- spare ports ----

    async def open_ports(self, ssh: SshClient, server_ip: str, port: str) -> str | None:
        """Lead a range of UDP ports to the container. Best effort: without them everything works as before."""
        return await self._ports(ssh, "open_ports.sh", server_ip, port)

    async def read_ports(self, ssh: SshClient, server_ip: str, port: str) -> str | None:
        """The range as it is on the server now ("" if there is none, None if the server did not say).

        A server that has never got a range is not changed. A rule that something cleared is put back.
        """
        return await self._ports(ssh, "check_ports.sh", server_ip, port)

    async def _ports(self, ssh: SshClient, script: str, server_ip: str, port: str) -> str | None:
        text = templates.load_protocol(self.spec.script_folder, script)
        out = (await ssh.run(templates.replace_vars(text, self.install_vars(server_ip, port)))).stdout
        found = _PORTS_RE.search(out)
        return None if found is None else found[1].replace("none", "")

    async def check_ports(self, server_ip: str, port: str, ports: str | None) -> bool:
        """Knock on the range from outside and remember the answer in the material. True: it has changed."""
        old = self.material
        if ports is None:
            return False
        host = ""
        if ports:
            seen = await hysteria_probe.spare_ports_open(
                server_ip, int(port or self.spec.default_port), ports, old.hysteria_obfs_password
            )
            if seen is None:  # the hub cannot tell now: what it saw before stays
                seen = (old.hop_ports, old.hop_host) == (ports, server_ip)
            host = server_ip if seen else ""
        self._material = replace(old, hop_ports=ports, hop_host=host)
        return self._material != old

    def _open_ports_for(self, server_ip: str) -> str:
        return self.material.hop_ports if self.material.hop_host == server_ip else ""

    # ---- clients ----

    async def add_client(self, ssh: SshClient, server_ip: str, port: str, name: str) -> ClientMaterial:
        cid = self._check_id(keys.gen_client_cn())
        password = keys.gen_client_cn()
        await ssh.upload_to_container(
            self.spec.container, f"{cid} {password}\n", self.spec.hysteria_users_path, append=True
        )
        await base.append_client_row(ssh, self.spec, cid, name)
        return ClientMaterial(client_id=cid, client_private_key=password)

    async def revoke_client(self, ssh: SshClient, client_id: str) -> None:
        cid = self._check_id(client_id)
        raw = await ssh.read_container_text(self.spec.container, self.spec.hysteria_users_path)
        kept = [ln for ln in raw.splitlines() if ln.split() and ln.split()[0] != cid]
        new_text = ("\n".join(kept) + "\n") if kept else ""
        await ssh.upload_to_container(self.spec.container, new_text, self.spec.hysteria_users_path, append=False)
        await base.remove_client_row(ssh, self.spec, cid)

    # ---- suspend / resume (лимит трафика, Этап 3b) ----
    #
    # suspend убирает строку `cid password` только из файла токенов (clientsTable НЕ трогаем);
    # resume возвращает ТУ ЖЕ пару (cid из client_id, пароль из client_private_key). cid уникален —
    # новый выданный конфиг «слот» не займёт, конфиг пользователя не меняется.

    async def suspend_client(self, ssh: SshClient, material: ClientMaterial) -> None:
        cid = self._check_id(material.client_id)
        raw = await ssh.read_container_text(self.spec.container, self.spec.hysteria_users_path)
        kept = [ln for ln in raw.splitlines() if ln.split() and ln.split()[0] != cid]
        if len(kept) == len([ln for ln in raw.splitlines() if ln.split()]):
            return  # строки нет — no-op
        new_text = ("\n".join(kept) + "\n") if kept else ""
        await ssh.upload_to_container(self.spec.container, new_text, self.spec.hysteria_users_path, append=False)

    async def resume_client(self, ssh: SshClient, material: ClientMaterial) -> None:
        cid = self._check_id(material.client_id)
        password = material.client_private_key
        raw = await ssh.read_container_text(self.spec.container, self.spec.hysteria_users_path)
        if any(ln.split() and ln.split()[0] == cid for ln in raw.splitlines()):
            return  # уже на месте — no-op
        await ssh.upload_to_container(
            self.spec.container, f"{cid} {password}\n", self.spec.hysteria_users_path, append=True
        )

    async def list_clients(self, ssh: SshClient) -> list[dict]:
        return await base.read_clients_table(ssh, self.spec)

    async def list_client_ids(self, ssh: SshClient) -> set[str]:
        """Живые клиенты = первый столбец файла токенов.

        Как awg/openvpn (contract: no false revoke): пустой/сбойный ответ НЕ трактуем как «нет
        клиентов». Сначала читаем config.yaml как sentinel — здоровый контейнер всегда содержит
        `listen:`; его отсутствие = сбой чтения → raise, чтобы sync выставил readable=False и не
        сделал ложный revoke. Пустой users при живом config — легитимный «ноль клиентов».
        """
        cfg = await ssh.read_container_text(self.spec.container, self.spec.hysteria_config_path)
        if "listen:" not in cfg:
            raise errors.make("internal", "hysteria2: не удалось прочитать config.yaml")
        raw = await ssh.read_container_text(self.spec.container, self.spec.hysteria_users_path)
        return {parts[0] for ln in raw.splitlines() if (parts := ln.split())}

    # ---- точная online-статистика (trafficStats API) ----

    async def enable_stats(self, ssh: SshClient) -> str:
        """Идемпотентно включить trafficStats API в config.yaml; вернуть его секрет (для коллектора).

        Если блок уже есть — перечитываем секрет из конфига (без рестарта). Если нет — дописываем
        top-level блок (listen 127.0.0.1:9999 + новый 32-hex secret) и рестартим контейнер.
        Секрет нужен коллектору для Authorization при чтении /online — сохраняется в материале.
        """
        cfg = await ssh.read_container_text(self.spec.container, self.spec.hysteria_config_path)
        if "listen:" not in cfg:
            raise errors.make("internal", "hysteria2: не удалось прочитать config.yaml")
        if re.search(r"^trafficStats:", cfg, re.MULTILINE):
            secret = await self._read_stats_secret(ssh)
            if secret:
                return secret  # уже включено — контейнер не трогаем
            # блок есть, но секрет не вычитался — пересоздаём блок ниже (редкий случай)
        secret = secrets.token_hex(16)  # 32 hex-символа
        block = f"\ntrafficStats:\n  listen: {_STATS_LISTEN}\n  secret: {secret}\n"
        await ssh.upload_to_container(self.spec.container, block, self.spec.hysteria_config_path, append=True)
        await ssh.run(f"sudo docker restart {self.spec.container}")
        await ssh.restarted(self.spec.id)
        return secret

    async def _read_stats_secret(self, ssh: SshClient) -> str:
        """Перечитать секрет trafficStats из config.yaml (пусто, если нет). Валидируем как hex."""
        cmd = f'sudo docker exec {self.spec.container} sh -c "{_READ_SECRET_AWK} {self.spec.hysteria_config_path}"'
        try:
            res = await ssh.run(cmd)
        except SshError:
            return ""
        secret = res.stdout.strip()
        return secret if _HEX_RE.fullmatch(secret) else ""

    async def query_online(self, ssh: SshClient, secret: str) -> int | None:
        """Read-only: онлайн-клиенты через GET /online. НИКОГДА не включает stats/не рестартит.

        Без секрета (stats не включён) → None. Ошибка/пустой ответ → None. См. parse_hysteria_online.
        """
        if not secret or not _HEX_RE.fullmatch(secret):
            return None
        cmd = (
            f"sudo docker exec {self.spec.container} curl -s "
            f'-H "Authorization: {secret}" http://{_STATS_LISTEN}/online 2>/dev/null'
        )
        try:
            res = await ssh.run(cmd)
        except SshError:
            return None
        if res.exit_status != 0:
            return None
        return parse_hysteria_online(res.output)

    async def adopt(self, ssh: SshClient) -> ServerMaterial:
        """Считать материал уже установленного контейнера (obfs/cert/sni)."""
        obfs = (await ssh.read_container_text(self.spec.container, self.spec.hysteria_obfs_file)).strip()
        cert_sha = (await ssh.read_container_text(self.spec.container, self.spec.hysteria_cert_sha_file)).strip()
        return ServerMaterial(hysteria_obfs_password=obfs, hysteria_cert_sha256=cert_sha, site=self.spec.hysteria_sni)

    async def status(self, ssh: SshClient) -> bool:
        res = await ssh.run(f"sudo docker inspect -f '{{{{.State.Running}}}}' {self.spec.container}")
        return "true" in res.stdout.lower()

    # ---- сборка артефакта (чистая, без SSH) ----

    def build_core(self, *, server_ip: str, port: str, client: ClientMaterial) -> dict[str, Any]:
        return core_config.hysteria2(
            server=server_ip,
            port=port or self.spec.default_port,
            password=client.client_private_key,
            sni=self.material.site or self.spec.hysteria_sni,
            obfs_password=self.material.hysteria_obfs_password,
            cert_sha256=self.material.hysteria_cert_sha256,
            hop_ports=self._open_ports_for(server_ip),
        )

    def build_artifact(self, *, server_ip: str, port: str, server_name: str, client: ClientMaterial) -> ConfigArtifact:
        url = vpn_uri.build_hysteria2_url(
            password=client.client_private_key,
            host=server_ip,
            port=port or self.spec.default_port,
            sni=self.material.site or self.spec.hysteria_sni,
            obfs_password=self.material.hysteria_obfs_password,
            pin_sha256=self.material.hysteria_cert_sha256,
            hop_ports=self._open_ports_for(server_ip),
            alias=server_name or "Hysteria2",
        )
        return ConfigArtifact(
            conf_text=url,
            vpn_url=url,
            filename=f"{(server_name or 'server').replace(' ', '_')}-hysteria2.txt",
            hint="Скопируйте ссылку hysteria2:// и добавьте в Hiddify / Karing / sing-box.",
        )
