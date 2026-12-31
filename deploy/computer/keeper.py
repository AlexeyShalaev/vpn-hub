"""Runs a hub on the computer of its owner: its own PostgreSQL and the hub itself, both seen only from this computer.

The app starts it and holds the other end of the standard input. The first line there is the plan, with the secrets, so
that no list of processes shows them. When the input ends, because the app is closed or gone, everything stops in order.
Each line of the output is a JSON object: a step, the last of them `ready`, or `trouble`. What the hub and PostgreSQL
write goes to files.
"""

import asyncio
import base64
import hashlib
import hmac
import json
import os
import secrets
import shutil
import socket
import subprocess
import sys
import threading
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
WINDOWS = sys.platform == "win32"
LOG_LIMIT = 4 << 20

say = sys.stdout  # main() keeps the real one here


def tell(**words: object) -> None:
    print(json.dumps(words), file=say, flush=True)


class Trouble(Exception):
    def __init__(self, kind: str, words: str) -> None:
        super().__init__(words)
        self.kind = kind


def plain(path: Path) -> str:
    """PostgreSQL does not start from C:\\Users\\Юлия: Windows has a short name for that, C:\\Users\\4B1A~1."""
    if not WINDOWS or str(path).isascii():
        return str(path)
    import ctypes  # noqa: PLC0415

    short = ctypes.create_unicode_buffer(1024)
    if ctypes.windll.kernel32.GetShortPathNameW(str(path), short, len(short)) and short.value.isascii():
        return short.value
    raise Trouble("path", str(path))


def scram(password: str) -> str:
    """What PostgreSQL itself keeps instead of a password. initdb takes it as well, so no file ever has the password."""
    salt, rounds = secrets.token_bytes(16), 4096
    salted = hashlib.pbkdf2_hmac("sha256", password.encode(), salt, rounds)
    client = hashlib.sha256(hmac.digest(salted, b"Client Key", "sha256")).digest()
    server = hmac.digest(salted, b"Server Key", "sha256")
    salt64, client64, server64 = (base64.b64encode(one).decode() for one in (salt, client, server))
    return f"SCRAM-SHA-256${rounds}:{salt64}${client64}:{server64}"


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def tail(file: Path) -> str:
    try:
        return file.read_text("utf-8", "replace")[-1500:].strip()
    except OSError:
        return ""


class Base:
    """PostgreSQL in the folder of the person. Nobody else on this computer knows the password."""

    def __init__(self, home: Path, password: str) -> None:
        self.data, self.log, self.password = home / "data", home / "base.log", password
        self.port = 0

    def run(self, program: str, folder: Path, *args: object) -> int:
        exe = Path(plain(HERE)) / "postgres" / "bin" / (program + (".exe" if WINDOWS else ""))
        # a file and not a pipe: the server inherits it and would keep a pipe open
        with self.log.open("ab") as log:
            return subprocess.run(
                [exe, "-D", str(Path(plain(folder.parent)) / folder.name), *map(str, args)],
                stdin=subprocess.DEVNULL,
                stdout=log,
                stderr=log,
                creationflags=subprocess.CREATE_NO_WINDOW if WINDOWS else 0,
                check=False,
            ).returncode

    def make(self) -> None:
        fresh, secret = self.data.with_name("data.new"), self.data.with_name("data.key")
        shutil.rmtree(fresh, ignore_errors=True)
        secret.unlink(missing_ok=True)
        try:
            with open(os.open(secret, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as file:
                file.write(scram(self.password))
            key = Path(plain(secret.parent)) / secret.name
            words = ("-U", "vpnhub", "-A", "scram-sha-256", "-E", "UTF8", "--no-locale", "--no-instructions")
            if self.run("initdb", fresh, f"--pwfile={key}", *words):
                raise Trouble("base", tail(self.log))
        finally:
            secret.unlink(missing_ok=True)
        with (fresh / "postgresql.conf").open("a", encoding="utf-8") as conf:
            conf.write(
                "\nlisten_addresses = '127.0.0.1'\nunix_socket_directories = ''\nmax_connections = 40\n"
                "shared_buffers = 32MB\njit = off\nlog_timezone = 'UTC'\ntimezone = 'UTC'\n"
            )
        fresh.rename(self.data)

    async def ask(self, words: str, base: str = "postgres", port: int = 0) -> list:
        import asyncpg  # noqa: PLC0415 — main() tells first where it is

        line = await asyncpg.connect(
            host="127.0.0.1", port=port or self.port, user="vpnhub", password=self.password, database=base, timeout=5
        )
        try:
            return await line.fetch(words)
        finally:
            await line.close()

    def left(self) -> None:
        """A server that outlived the last keeper has to stop: it may be of another version. Its number alone proves
        nothing, after a restart of the computer it may belong to any other program. The password does."""
        lock = self.data / "postmaster.pid"
        try:
            port = int(lock.read_text().splitlines()[3])
        except FileNotFoundError:
            return
        except (OSError, ValueError, IndexError):
            port = 0
        for _ in range(3 if port else 0):
            try:
                asyncio.run(self.ask("SELECT 1", port=port))
            except Exception:  # a refusal, a stranger, silence
                time.sleep(1)
                continue
            self.run("pg_ctl", self.data, "stop", "-m", "fast", "-w", "-t", 60)
            return
        lock.unlink(missing_ok=True)

    def start(self) -> None:
        self.left()
        for _ in range(3):  # somebody may take the port between the look and the start
            self.port = free_port()
            if not self.run("pg_ctl", self.data, "start", "-w", "-t", 120, "-o", f"-p {self.port}"):
                break
        else:
            raise Trouble("base", tail(self.log))
        if not asyncio.run(self.ask("SELECT 1 FROM pg_database WHERE datname = 'hub'")):
            asyncio.run(self.ask("CREATE DATABASE hub"))

    def stop(self) -> None:
        self.run("pg_ctl", self.data, "stop", "-m", "fast", "-w", "-t", 60)

    @property
    def address(self) -> str:
        return f"postgresql+asyncpg://vpnhub:{self.password}@127.0.0.1:{self.port}/hub"


def keep_small(*logs: Path) -> None:
    while True:
        for log in logs:
            try:
                if log.stat().st_size > LOG_LIMIT:
                    shutil.copyfile(log, log.with_suffix(".old"))
                    os.truncate(log, 0)
            except OSError:
                pass
        time.sleep(600)


def main() -> int:
    global say
    plan = json.loads(sys.stdin.readline())
    home = Path(plan["home"])
    home.mkdir(parents=True, exist_ok=True)
    os.chdir(home)
    log = home / "hub.log"
    # everything that anybody prints goes to the file, and only tell() talks to the app
    say = os.fdopen(os.dup(1), "w", encoding="utf-8")
    file = os.open(log, os.O_CREAT | os.O_APPEND | os.O_WRONLY, 0o600)
    os.dup2(file, 1)
    os.dup2(file, 2)
    sys.stdout.reconfigure(encoding="utf-8", errors="replace", line_buffering=True)
    sys.stderr.reconfigure(encoding="utf-8", errors="replace", line_buffering=True)

    gone = threading.Event()

    def wait() -> None:
        while sys.stdin.read(4096):
            pass
        gone.set()

    threading.Thread(target=wait, daemon=True).start()

    version = (HERE / "VERSION").read_text().strip()
    seen, before = home / "version", home / "data.before"
    base = Base(home, plan["database"])
    threading.Thread(target=keep_small, args=(log, base.log), daemon=True).start()
    if not (base.data / "PG_VERSION").exists():
        tell(step="make")
        base.make()
    elif seen.exists() and seen.read_text().strip() != version:
        # A new version changes the base, and a copy lets the app go back. When this version has tried already and did
        # not get to its end, the copy of that time is the good one.
        mark = home / "data.before.for"
        if not (mark.exists() and mark.read_text() == version):
            tell(step="copy")
            base.left()
            fresh = home / "data.copy"
            for left in (fresh, before):
                shutil.rmtree(left, ignore_errors=True)
            shutil.copytree(base.data, fresh)
            fresh.rename(before)
            mark.write_text(version)
    tell(step="base")
    base.start()
    try:
        return serve(plan, base, version, gone)
    finally:
        base.stop()


def serve(plan: dict, base: Base, version: str, gone: threading.Event) -> int:
    home = Path(plan["home"])
    os.environ.update(
        DATABASE_URL=base.address,
        VPNHUB_MASTER_KEY=plan["master"],
        VPNHUB_BASE_URL=f"http://127.0.0.1:{plan['port']}",
        VPNHUB_BACKUP_DIR=str(home / "backups"),
        VPNHUB_PROVIDERS_FILE=str(home / "providers.yaml"),
        VPNHUB_METRICS_DISK_PATH=str(home),
        VPNHUB_METRICS_TOKEN=secrets.token_hex(16),  # nobody here asks for them
        VPNHUB_UPDATE_FEED_URL="off",
        VPNHUB_VERSION=version,
        VPNHUB_ON_COMPUTER="1",
        VPNHUB_ENTRY_KEY=plan["entry"],
    )
    import uvicorn  # noqa: PLC0415

    # Windows would let another program listen at the same port next to us, other systems keep it for a while after us
    door = socket.socket()
    door.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE if WINDOWS else socket.SO_REUSEADDR, 1)
    try:
        door.bind(("127.0.0.1", plan["port"]))
    except OSError as e:
        raise Trouble("port", str(e)) from e
    server = uvicorn.Server(
        uvicorn.Config("vpnhub.api.entrypoint:create_app", factory=True, access_log=False, timeout_graceful_shutdown=5)
    )

    def watch() -> None:
        while not server.started:
            if gone.wait(0.1):
                break
        else:
            (home / "version").write_text(version)
            tell(step="ready")
        gone.wait()
        server.should_exit = True

    tell(step="hub")
    threading.Thread(target=watch, daemon=True).start()
    server.run(sockets=[door])
    if not server.started and not gone.is_set():
        raise Trouble("hub", tail(home / "hub.log"))
    return 0


if __name__ == "__main__":
    # -I leaves out everything that the computer has of its own, so both folders are named here
    sys.path[:0] = [str(HERE / "site"), str(HERE / "hub" / "src")]
    try:
        code = main()
    except Trouble as e:
        tell(trouble=e.kind, words=str(e))
        code = 1
    except (Exception, SystemExit) as e:  # the app has to hear of any end
        tell(trouble="hub", words=f"{type(e).__name__}: {e}")
        code = 1
    sys.exit(code)
