"""Tries the hub that pack.py has packed: python deploy/computer/trial.py dist/vpn-hub-computer-linux-amd64.tar.zst

It works in a folder with letters that are not Latin, the way people are called, and removes it."""

import hmac
import json
import shutil
import socket
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

from compression import zstd

WINDOWS = sys.platform == "win32"
WINDOW = subprocess.CREATE_NO_WINDOW if WINDOWS else 0


class Hub:
    def __init__(self, top: Path) -> None:
        self.program, home = top / "Программа хаба", top / "Данные Юлии"
        self.home = home
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            port = s.getsockname()[1]
        self.plan = {"home": str(home), "database": "d" * 32, "master": "m" * 64, "entry": "e" * 64, "port": port}
        self.address = f"http://127.0.0.1:{port}"
        self.keeper: subprocess.Popen | None = None
        self.browser = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(CookieJar()))

    def start(self) -> dict:
        exe = self.program / "python" / ("python.exe" if WINDOWS else "bin/python3.15")
        since = time.monotonic()
        self.keeper = subprocess.Popen(
            [exe, "-I", self.program / "keeper.py"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, creationflags=WINDOW
        )
        self.keeper.stdin.write((json.dumps(self.plan) + "\n").encode())
        self.keeper.stdin.flush()
        steps = []
        for line in self.keeper.stdout:
            said = json.loads(line)
            steps.append(said.get("step") or said["trouble"])
            if steps[-1] == "ready" or "trouble" in said:
                break
        print(f"{time.monotonic() - since:.1f} s", *steps, flush=True)
        return steps

    def stop(self) -> None:
        since = time.monotonic()
        self.keeper.stdin.close()
        assert self.keeper.stdout.read() == b""
        assert self.keeper.wait(60) == 0
        print(f"{time.monotonic() - since:.1f} s to stop", flush=True)

    def enter(self) -> None:
        until, nonce = int(time.time()) + 60, str(time.time())
        sign = hmac.new(self.plan["entry"].encode(), f"{until}\n{nonce}\n/".encode(), "sha256").hexdigest()
        with self.browser.open(f"{self.address}/api/v1/auth/entry?until={until}&nonce={nonce}&sign={sign}") as page:
            assert b"<div id=" in page.read(), "the panel is not there"

    def ask(self, method: str, path: str, body: dict | None = None):
        words = json.dumps(body).encode() if body else None
        headers = {"Content-Type": "application/json", "X-Requested-With": "trial"}
        request = urllib.request.Request(f"{self.address}/api/v1{path}", words, headers, method=method)
        with self.browser.open(request) as answer:
            return json.loads(answer.read())

    def close(self) -> None:
        if self.keeper and not self.keeper.stdin.closed:
            self.keeper.stdin.close()
            self.keeper.wait(60)


def main(pack: str, top: Path, hub: Hub) -> None:
    hub.program.mkdir()
    with zstd.open(pack) as packed, tarfile.open(fileobj=packed, mode="r|") as archive:
        archive.extractall(hub.program, filter="tar")

    assert hub.start() == ["make", "base", "hub", "ready"]
    try:
        hub.ask("GET", "/groups")
        raise AssertionError("a stranger is let in")
    except urllib.error.HTTPError as e:
        assert e.code == 401
    hub.enter()
    me = hub.ask("GET", "/auth/me")
    assert me["isAdmin"] and me["onComputer"], me
    group = hub.ask("POST", "/groups", {"name": "Семья"})
    copy = hub.ask("POST", "/admin/system/backups")
    print("a copy:", copy)

    taken = Hub(top)
    taken.plan |= {"home": str(top / "other"), "port": hub.plan["port"]}
    assert taken.start()[-1] == "port", "somebody else may listen at our port"
    taken.keeper.wait(60)

    hub.keeper.kill()  # and PostgreSQL is left alone
    hub.keeper.wait()
    assert hub.start() == ["base", "hub", "ready"]
    assert [one["id"] for one in hub.ask("GET", "/groups")] == [group["id"]]
    hub.stop()

    (hub.home / "version").write_text("0.0.1")
    assert hub.start() == ["copy", "base", "hub", "ready"]
    assert [one["name"] for one in hub.ask("GET", "/groups")] == ["Семья"]
    hub.stop()
    assert (hub.home / "data.before" / "PG_VERSION").exists()

    # the new version did not come to its end, and the copy of the time before it stays
    (hub.home / "version").write_text("0.0.1")
    assert hub.start() == ["base", "hub", "ready"]
    hub.stop()


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    place = Path(tempfile.mkdtemp(prefix="hub-"))
    ours = Hub(place)
    try:
        main(sys.argv[1], place, ours)
    except BaseException:
        for log in place.rglob("*.log"):
            print(f"== {log.name}\n{log.read_text('utf-8', 'replace')[-4000:]}")
        raise
    finally:
        ours.close()
        shutil.rmtree(place, ignore_errors=True)
