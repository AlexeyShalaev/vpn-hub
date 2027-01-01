"""SSH-транспорт для provisioning (asyncssh) — порт SshSession/SshClient из amnezia-client.

Реплицирует ключевое поведение официального клиента:
- Скрипты Amnezia — это один логический bash-скрипт (строки склеены через `\\`), поэтому
  выполняем весь текст одной командой (эквивалентно построчному exec клиента, но надёжнее
  для многострочных конструкций). cwd/env между вызовами НЕ сохраняются.
- Коды возврата не используются для диагностики — ошибки детектируются по подстрокам в
  объединённом stdout+stderr (см. script_runner). exit_status отдаём дополнительно.
- sudo — только беспарольный (`sudo -n`), пароль нигде не передаётся (как в Amnezia).
- Файлы на хост — по SFTP; в контейнер — через /tmp staging + `docker cp` (+`cat >>` для append);
  чтение из контейнера — `docker exec ... xxd -p` + hex-декод.
"""

from __future__ import annotations

import asyncio
import re
import secrets
import shlex
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from typing import Any

import asyncssh

from vpnhub.infra.dial import dial
from vpnhub.infra.provisioning.errors import MESSAGES


class SshError(Exception):
    """Ошибка SSH-транспорта (подключение/канал), не бизнес-ошибка provisioning."""

    code = "ssh"  # key of errors.MESSAGES and of the hints in remediation


class PasswordExpiredError(SshError):
    """The server lets Hub in, but runs nothing until its owner sets a new password."""

    code = "password_expired"

    def __init__(self) -> None:
        super().__init__(MESSAGES[self.code])


KEY_WRONG = "SSH-ключ не читается. Вставьте закрытый ключ целиком, вместе со строками BEGIN и END"
KEY_PUBLIC = "Это открытый ключ, а нужен закрытый: файл без окончания .pub"
KEY_LOCKED = "SSH-ключ закрыт паролем. Снимите с него пароль командой ssh-keygen -p и вставьте ключ заново"
KEY_PUTTY = "Это ключ PuTTY. Откройте его в PuTTYgen и сохраните: Conversions → Export OpenSSH key"
DROPPED = "Соединение оборвалось, пока сервер выполнял команду"

# What sshd (PAM) and sudo say in place of running the command. New servers of some providers start like this.
_EXPIRED = (
    "Password change required but no TTY available",
    "You are required to change your password immediately",
    "Account or password is expired, reset your password",
)


@dataclass(frozen=True)
class ServerCreds:
    host: str
    port: int
    username: str
    auth: str  # "key" | "password"
    secret: str = field(repr=False)
    authorize: Callable[[], Awaitable[None]] | None = field(default=None, repr=False, compare=False)
    # Called with the protocol id after Hub itself restarted that protocol's container (history timeline).
    on_restart: Callable[[str], Awaitable[None]] | None = field(default=None, repr=False, compare=False)
    # Host key of the server ("ssh-ed25519 AAAA…"): connect only to a machine that has it. None — trust any.
    host_key: str | None = field(default=None, repr=False, compare=False)
    # Called with the host key after every successful login.
    on_host_key: Callable[[str], Awaitable[None]] | None = field(default=None, repr=False, compare=False)


@dataclass(frozen=True)
class SshResult:
    stdout: str
    stderr: str
    exit_status: int

    @property
    def output(self) -> str:
        """Объединённый вывод — Amnezia матчит ошибки по нему целиком."""
        return (self.stdout or "") + (self.stderr or "")


_KEY = re.compile(r"-----BEGIN ([A-Z0-9 ]*PRIVATE KEY)-----(.*?)-----END \1-----", re.DOTALL)


def read_key(text: str) -> asyncssh.SSHKey:
    """The private key of a server. The panel once took it in a field of one line, which drops the line breaks."""
    text = text.strip()
    found = _KEY.search(text)
    # an old form of a key with a password has headers with a colon, and their lines must stay as they are
    if found and ":" not in found[2]:
        body = "".join(found[2].split())
        lines = [body[i : i + 64] for i in range(0, len(body), 64)]
        text = "\n".join([f"-----BEGIN {found[1]}-----", *lines, f"-----END {found[1]}-----", ""])
    try:
        return asyncssh.import_private_key(text)
    except (asyncssh.KeyImportError, asyncssh.KeyEncryptionError, ValueError) as e:
        if text.startswith("PuTTY-User-Key-File"):
            raise SshError(KEY_PUTTY) from e
        if text.startswith(("ssh-", "ecdsa-", "sk-")):
            raise SshError(KEY_PUBLIC) from e
        if "passphrase" in str(e).lower():
            raise SshError(KEY_LOCKED) from e
        raise SshError(KEY_WRONG) from e


_QUESTION = re.compile(r"password:\s*$", re.IGNORECASE)
_OLD = re.compile(r"current|old", re.IGNORECASE)
_SHELL = re.compile(r"[$#>] $")


def _last(text: str) -> str:
    return text.strip().splitlines()[-1]


def _public(key: asyncssh.SSHKey) -> str:
    """Type and body only: the comment is not a part of the key."""
    return " ".join(key.export_public_key("openssh").decode().split()[:2])


def _algorithms(key: asyncssh.SSHKey) -> list[str]:
    name = key.get_algorithm()
    return ["rsa-sha2-256", "rsa-sha2-512", "ssh-rsa"] if name == "ssh-rsa" else [name]


def fingerprint(host_key: str) -> str:
    """The form the owner sees in the terminal and in the panel of the provider: SHA256:…"""
    return asyncssh.import_public_key(host_key).get_fingerprint()


async def read_host_key(host: str, port: int, *, like: str | None = None, timeout: float = 10.0) -> str | None:
    """Ask a machine for its host key without logging in: no user name, no password, no key goes there.

    like: ask for a key of the same type. None — the machine answers, but has no such key.
    OSError — nobody answers with SSH there.
    """
    options: dict[str, Any] = {}
    if like:
        options["server_host_key_algs"] = _algorithms(asyncssh.import_public_key(like))
    try:
        async with asyncio.timeout(timeout):
            sock = (await dial(host, port, timeout)).sock
            key = await asyncssh.get_server_host_key(host, port, sock=sock, **options)
    except asyncssh.KeyExchangeFailed:
        return None
    except asyncssh.Error as e:
        raise OSError(str(e)) from e
    return _public(key) if key is not None else None


def _rand_name() -> str:
    return secrets.token_hex(8)  # 16 hex-символов, как Utils::getRandomString(16)


class SshClient:
    """Асинхронный SSH-клиент к одному серверу. Использовать как async context manager."""

    def __init__(self, creds: ServerCreds, *, connect_timeout: float = 20.0) -> None:
        self.creds = creds
        self._connect_timeout = connect_timeout
        self._conn: asyncssh.SSHClientConnection | None = None

    async def __aenter__(self) -> SshClient:
        await self.connect()
        return self

    async def __aexit__(self, *exc: object) -> None:
        await self.close()

    async def connect(self) -> None:
        if self.creds.authorize:
            await self.creds.authorize()
        opts: dict[str, Any] = {
            "host": self.creds.host,
            "port": int(self.creds.port or 22),
            "username": self.creds.username or "root",
            "known_hosts": None,  # self-hosted: доверяем хосту при первом подключении (как libssh accept)
            "connect_timeout": self._connect_timeout,
            # keepalive на транспорте: если пир перестал отвечать после установления сессии
            # (firewall-blackhole, NAT idle-timeout, зависший `docker ps`), рвём соединение через
            # ~interval*count секунд. Иначе conn.run() без таймаута висел бы бесконечно — connect_timeout
            # покрывает только фазу подключения, но не уже открытый канал.
            "keepalive_interval": 10,
            "keepalive_count_max": 3,
        }
        if self.creds.host_key:
            pinned = asyncssh.import_public_key(self.creds.host_key)
            opts |= {"known_hosts": ([pinned], [], []), "server_host_key_algs": _algorithms(pinned)}
        if self.creds.auth == "password":
            opts["password"] = self.creds.secret
        else:
            opts["client_keys"] = [read_key(self.creds.secret)]
        try:
            started = asyncio.get_running_loop().time()
            opts["sock"] = (await dial(opts["host"], opts["port"], self._connect_timeout)).sock
            # на вход остаётся не всё время, но и не крохи: соединение могло открыться в последний момент
            spent = asyncio.get_running_loop().time() - started
            opts["connect_timeout"] = max(5.0, self._connect_timeout - spent)
            self._conn = await asyncssh.connect(**opts)
        except (OSError, asyncssh.Error) as e:
            raise SshError(f"Не удалось подключиться к {self.creds.host}: {e}") from e
        host_key = self._conn.get_server_host_key()
        if host_key is not None and self.creds.on_host_key:
            await self.creds.on_host_key(_public(host_key))

    async def close(self) -> None:
        if self._conn is not None:
            self._conn.close()
            await self._conn.wait_closed()
            self._conn = None

    @property
    def _c(self) -> asyncssh.SSHClientConnection:
        if self._conn is None:
            raise SshError("SSH-соединение не установлено")
        return self._conn

    # ------------------------------------------------------------------ exec ---

    async def run(self, command: str, *, stdin: str | None = None) -> SshResult:
        """Выполнить команду/скрипт целиком; вернуть stdout/stderr/exit_status."""
        if self.creds.authorize:
            await self.creds.authorize()
        try:
            r = await self._c.run(command, check=False, input=stdin)
        except asyncssh.Error as e:
            raise SshError(f"Ошибка выполнения команды: {e}") from e
        # No status and no signal: the channel closed before the command ended. What came so far is a part of
        # the answer, and a part must not pass for the whole: a cut list reads as "the rest is gone".
        if r.exit_status is None and r.exit_signal is None:
            raise SshError(DROPPED)
        res = SshResult(
            stdout=r.stdout if isinstance(r.stdout, str) else (r.stdout or b"").decode(errors="replace"),
            stderr=r.stderr if isinstance(r.stderr, str) else (r.stderr or b"").decode(errors="replace"),
            exit_status=r.exit_status if isinstance(r.exit_status, int) else -1,
        )
        if res.exit_status != 0 and any(text in res.stderr for text in _EXPIRED):
            raise PasswordExpiredError
        return res

    async def answer_password_change(self, new: str, *, timeout: float = 30.0) -> str:
        """Answer the questions of `passwd`, which sshd starts in place of the shell of an expired account.

        Returns what the server said, without the passwords. Whether the new password works is for the caller
        to find out by logging in with it: the texts differ between systems.
        """
        if self.creds.authorize:
            await self.creds.authorize()
        said, asked = "", ""
        try:
            async with (
                asyncio.timeout(timeout),
                self._c.create_process(term_type="dumb", stderr=asyncssh.STDOUT, env={"LC_ALL": "C"}) as process,
            ):
                while chunk := await process.stdout.read(1024):
                    said += chunk
                    asked += chunk
                    if not _QUESTION.search(asked):
                        # a shell instead of `passwd`: nothing to answer, and a password must not land there
                        if _SHELL.search(asked):
                            break
                        continue
                    process.stdin.write((self.creds.secret if _OLD.search(_last(asked)) else new) + "\n")
                    asked = ""
        except TimeoutError:
            said += "\n(timeout)"
        except (OSError, asyncssh.Error) as e:
            raise SshError(f"Ошибка выполнения команды: {e}") from e
        for secret in (new, self.creds.secret):
            said = said.replace(secret, "…")
        return said

    # Amnezia runScript == выполнение всего скрипта (строки склеены через `\`).
    run_script = run

    async def restarted(self, proto_id: str) -> None:
        """Report a container restart done by Hub through this session."""
        if self.creds.on_restart:
            await self.creds.on_restart(proto_id)

    # ----------------------------------------------------------- file upload ---

    async def upload_to_host(self, data: str | bytes, remote_path: str) -> None:
        if self.creds.authorize:
            await self.creds.authorize()
        payload = data.encode() if isinstance(data, str) else data
        try:
            async with self._c.start_sftp_client() as sftp, sftp.open(remote_path, "wb") as f:
                await f.write(payload)
        except (OSError, asyncssh.Error) as e:
            raise SshError(f"SFTP upload не удался ({remote_path}): {e}") from e

    async def upload_to_container(
        self, container: str, data: str | bytes, path: str, *, append: bool = False
    ) -> SshResult:
        """Загрузить текст/файл в контейнер (порт uploadTextFileToContainer)."""
        tmp = f"/tmp/{_rand_name()}.tmp"  # noqa: S108 — путь на удалённом управляемом хосте, не локальный
        await self.upload_to_host(data, tmp)
        q_path = shlex.quote(path)
        await self.run(f'sudo docker exec -i {container} mkdir -p "$(dirname {q_path})"')
        if append:
            res = await self.run(f"sudo docker cp {tmp} {container}:{tmp}")
            res = await self.run(f'sudo docker exec -i {container} sh -c "cat {tmp} >> {q_path}"')
        else:
            res = await self.run(f"sudo docker cp {tmp} {container}:/{path.lstrip('/')}")
        await self.run(f"sudo shred -u {tmp}")
        return res

    async def read_container_file(self, container: str, path: str) -> bytes:
        """Прочитать файл из контейнера (docker exec + xxd -p + hex-декод)."""
        q_path = shlex.quote(path)
        res = await self.run(f"sudo docker exec -i {container} sh -c \"xxd -p '{path}'\"")
        hex_str = "".join(res.stdout.split())
        try:
            return bytes.fromhex(hex_str)
        except ValueError:
            # fallback: возможно xxd отсутствует — пробуем cat
            res = await self.run(f"sudo docker exec -i {container} cat {q_path}")
            return res.stdout.encode()

    async def read_container_text(self, container: str, path: str) -> str:
        return (await self.read_container_file(container, path)).decode(errors="replace").strip()

    async def run_container_script(self, container: str, script: str, *, use_sh: bool = False) -> SshResult:
        """Загрузить и выполнить скрипт ВНУТРИ контейнера как единый файл (порт runContainerScript)."""
        fname = f"/opt/amnezia/{_rand_name()}.sh"
        await self.upload_to_container(container, script, fname, append=False)
        shell = "sh" if use_sh else "bash"
        res = await self.run(f"sudo docker exec -i {container} {shell} {fname}")
        await self.run(f"sudo docker exec -i {container} rm {fname}")
        return res

    async def container_exec(self, container: str, command: str, *, detach: bool = False) -> SshResult:
        flag = "-d" if detach else "-i"
        return await self.run(f"sudo docker exec {flag} {container} {command}")
