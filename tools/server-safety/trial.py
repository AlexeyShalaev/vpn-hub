"""Protection and update of a server, tried on a virtual machine with a real kernel (see vm.sh).

Runs the real services of Hub against it: install, facts, protection without a restart, update with a restart,
a server that does not come back. DATABASE_URL points to an empty PostgreSQL database.
Usage: python trial.py <work dir of vm.sh>
"""

import asyncio
import json
import socket
import ssl
import sys
import time
from pathlib import Path

from sqlalchemy.ext.asyncio import async_sessionmaker, create_async_engine

from vpnhub.api.config import Settings
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.ssh import ServerCreds, SshClient
from vpnhub.infra.uow import build_uow
from vpnhub.services import server_system
from vpnhub.services.server_system import ServerSystemService
from vpnhub.services.servers import ServerService
from vpnhub.services.sync import SyncService

HOST = "10.77.0.2"
OPTIONS = b"\x01\x01\x01\x00"  # three times "no operation" and the end of the list: harmless, but options
WORK = Path(sys.argv[1])
KEY = (WORK / "key").read_text()
XRAY = "$(sudo docker inspect -f '{{.State.Pid}}' amnezia-xray)"
# 127.0.0.11 is the name server of Docker itself, nobody outside reaches it. Some kernels cannot list MPTCP
# sockets for ss, so they are also counted.
MPTCP = f"sudo nsenter -t {XRAY} -n ss -HMln | grep -v ' 127[.]0[.]0[.]11:'"
MPTCP_COUNT = f"sudo awk '$1 == \"MPTCP\" {{ print $3 }}' /proc/{XRAY}/net/protocols"
IPTABLES_RULE = "PREROUTING -p tcp -m u32 --u32 '0>>24&0x0f=6:15' -j DROP"
DROP_GUARD = (
    "sudo systemctl disable -q --now vpnhub-guard; sudo rm -f /usr/local/sbin/vpnhub-guard "
    "/etc/systemd/system/vpnhub-guard.service; sudo systemctl daemon-reload; sudo nft delete table ip vpnhub_guard; "
    f"sudo iptables -t raw -D {IPTABLES_RULE}"
)
failed: list[str] = []


def check(what: str, ok: object, note: object = "") -> None:
    print(f"{'ok  ' if ok else 'FAIL'} {what}" + (f": {note}" if note != "" else ""), flush=True)
    if not ok:
        failed.append(what)


def opens(port: int, options: bytes = b"", timeout: float = 3) -> bool:
    with socket.socket() as s:
        s.settimeout(timeout)
        if options:
            s.setsockopt(socket.IPPROTO_IP, socket.IP_OPTIONS, options)
        try:
            s.connect((HOST, port))
        except OSError:
            return False
        return True


def reality_answers() -> bool:
    """Xray shows a stranger the site it hides behind: its certificate proves that Xray itself works."""
    context = ssl.create_default_context()
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    try:
        with (
            socket.create_connection((HOST, 443), 5) as raw,
            context.wrap_socket(raw, server_hostname=pc.XRAY_DEFAULT_SITE),
        ):
            return True
    except OSError:
        return False


async def sh(command: str) -> str:
    async with SshClient(ServerCreds(HOST, 22, "owner", "key", KEY)) as ssh:
        return (await ssh.run(command)).output.strip()


def monitor(command: str) -> None:
    """Freezes and wakes the virtual machine."""
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(str(WORK / "monitor"))
        time.sleep(0.3)
        s.sendall(command.encode() + b"\n")
        time.sleep(0.3)


class Outage:
    """The longest time the port of Xray did not answer."""

    def __init__(self) -> None:
        self.longest, self.last, self.stop = 0.0, time.monotonic(), False

    async def __aenter__(self) -> "Outage":
        self.task = asyncio.create_task(self.watch())
        return self

    async def watch(self) -> None:
        while not self.stop:
            if await asyncio.to_thread(opens, 443, b"", 1):
                self.longest, self.last = max(self.longest, time.monotonic() - self.last), time.monotonic()
            await asyncio.sleep(0.25)

    async def __aexit__(self, *_: object) -> None:
        self.stop = True
        await self.task


async def main() -> None:
    settings = Settings(monitor_timeout=5.0)
    engine = create_async_engine(settings.database_url)
    uow = build_uow(async_sessionmaker(engine, expire_on_commit=False))
    servers, system, sync = (cls(uow, settings) for cls in (ServerService, ServerSystemService, SyncService))
    async with uow.transaction() as tx:
        owner = m.User(phone="+70000000000", name="Owner", password_hash="-", status="active")
        tx.session.add(owner)
        await tx.session.flush()
        uid = owner.id
    new = {"name": "Trial", "ip": HOST, "location": "Here", "sshUser": "owner", "auth": "key", "secret": KEY}
    sid = (await servers.create(uid, new))["id"]

    async def state() -> dict:
        return await servers.get(uid, sid)

    async def facts(**kw: bool) -> dict:
        started = time.monotonic()
        await system.refresh(sid, **kw)
        found = (await state())["system"]
        print(f"facts in {time.monotonic() - started:.1f} s: {json.dumps(found, ensure_ascii=False)}", flush=True)
        return found

    print("== a server as its hoster gave it")
    await servers.check(uid, sid)
    first = await facts(packages=False)
    check("the system is recognised", first["kernelState"] != "unknown", first["kernelState"])
    check("no protection yet", not first["guard"])
    await facts(packages=True)

    print("== installation", flush=True)
    for spec in (pc.XRAY, pc.AWG, pc.OUTLINE, pc.OPENVPN):
        started = time.monotonic()
        await servers.vpn_op(uid, sid, spec.vendor, "install", [spec.id])
        while (p := next(p for p in (await state())["protocols"] if p["proto"] == spec.id))["state"] == "installing":
            if time.monotonic() - started > 600:
                break
            await asyncio.sleep(3)
        check(f"{spec.id} is installed", p["state"] == "installed", p.get("error") or p["state"])
        if p["state"] != "installed":
            return
    ports = {"SSH, the host itself": 22, "Xray, published port": 443, "Outline, network of the host": 8443}
    ports["Outline, network of the host"] = int(
        next(p for p in (await state())["protocols"] if p["proto"] == pc.OUTLINE.id)["port"]
    )

    async def packets(dropped: bool, when: str) -> None:
        for what, port in ports.items():
            check(f"{when}: ordinary connection, {what}", opens(port))
            check(
                f"{when}: options are {'dropped' if dropped else 'accepted'}, {what}", opens(port, OPTIONS) != dropped
            )

    await packets(True, "new installation")
    check("Xray works", reality_answers())

    print("== an old installation gets the protection", flush=True)
    await sh(DROP_GUARD)
    await sh(
        "sudo docker exec amnezia-xray sed -i /multipathtcp/d /opt/amnezia/start.sh; sudo docker restart amnezia-xray"
    )
    await asyncio.sleep(5)
    many = int(await sh(MPTCP_COUNT))
    listed = await sh(MPTCP)
    print(f"MPTCP before: {many} sockets; {listed}")
    await packets(False, "before")
    check("before: seen as unprotected", not (await facts(packages=False))["guard"])
    async with Outage() as outage:
        started = time.monotonic()
        after = await system.protect(uid, sid)
        print(f"protected in {time.monotonic() - started:.1f} s")
    check("seen as protected", after["system"]["guard"])
    check("the VPN did not stop", outage.longest < 2, f"{outage.longest:.1f} s")
    await packets(True, "protected")
    print(await sh("sudo nft list table ip vpnhub_guard; systemctl is-enabled vpnhub-guard"))
    if has_nft := await sh("test -x /usr/sbin/nft && echo yes") == "yes":
        await sh("sudo iptables -F; sudo iptables -t raw -F; sudo systemctl restart nftables")
        await asyncio.sleep(1)
        check("stays when other rules are cleared", not opens(22, OPTIONS) and opens(22))
        await sh("sudo systemctl disable -q --now nftables; sudo systemctl restart docker")

    print(f"== without nft: iptables (nft was {'there' if has_nft else 'not there'})", flush=True)
    await sh("sudo nft delete table ip vpnhub_guard; printf '#!/bin/sh\\nexit 1\\n' | sudo tee /usr/local/sbin/nft")
    await sh("sudo chmod +x /usr/local/sbin/nft; sudo vpnhub-guard; sudo vpnhub-guard")
    await asyncio.sleep(10)
    print(await sh("sudo iptables --version; sudo iptables -t raw -S PREROUTING"))
    check("one rule", (await sh("sudo iptables -t raw -S PREROUTING")).count("--u32") == 1)
    await packets(True, "iptables")
    check("iptables: seen as protected", (await facts(packages=False))["guard"])
    await sh(f"sudo rm /usr/local/sbin/nft; sudo iptables -t raw -D {IPTABLES_RULE}")
    await sh("sudo systemctl restart vpnhub-guard")

    print("== update with a restart", flush=True)
    await servers.protocol_op(uid, sid, pc.OPENVPN.id, "stop")
    await sh("echo '# mine' | sudo tee -a /etc/ssh/sshd_config")
    # another installation holds the lock for the first 40 seconds
    hold = "import fcntl,time;f=open('/var/lib/dpkg/lock-frontend','w');fcntl.lockf(f,fcntl.LOCK_EX);time.sleep(40)"
    await sh(f'sudo systemd-run python3 -c "{hold}"')
    await servers.check(uid, sid)
    started, seen = time.monotonic(), ""
    async with Outage() as outage:
        await system.start_update(uid, sid, confirmed=True)
        while (job := (await state())["system"]["update"])["phase"] in ("updating", "restarting", "checking"):
            if (step := f"{job['phase']} {job['code'] or ''}") != seen:
                print(f"{time.monotonic() - started:5.0f} s  {step}", flush=True)
                seen = step
            await asyncio.sleep(1)
        total = time.monotonic() - started
        await asyncio.sleep(3)
    check("updated", job["phase"] == "done" and not job["code"], f"{job}, {total:.0f} s in all")
    check("the VPN was away", outage.longest < 180, f"{outage.longest:.0f} s")
    now = await facts(packages=False)
    check("the kernel is fixed", now["kernelState"] == "fixed", f"{first['kernel']} -> {now['kernel']}")
    check("nothing waits for a restart", not now["rebootPending"] and not now["updates"])
    await packets(True, "after the restart")
    check("Xray works again", reality_answers())
    left = int(await sh(MPTCP_COUNT))
    if listed:
        check("Xray listens without MPTCP now", not await sh(MPTCP), await sh(MPTCP))
    elif many:
        check("Xray listens without MPTCP now", left < many, f"{many} -> {left} sockets")
    else:
        print("??   MPTCP: this kernel shows it in no way, nothing is proven here")
    check("my settings are kept", "# mine" in await sh("sudo cat /etc/ssh/sshd_config"))
    boxes = await sh("sudo docker ps --format '{{.Names}}'")
    check("what the owner stopped stays stopped", "openvpn" not in boxes, " ".join(boxes.split()))

    print("== a server that does not come back in time", flush=True)
    server_system.RESTART_TIMEOUT = 45
    await system.start_update(uid, sid, confirmed=True)
    while (await state())["system"]["update"]["phase"] == "updating":
        await asyncio.sleep(1)
    while await asyncio.to_thread(opens, 22, b"", 1):
        await asyncio.sleep(0.5)
    monitor("stop")
    while (job := (await state())["system"]["update"])["phase"] == "restarting":
        await asyncio.sleep(1)
    check("the owner is told", job["code"] == "not_back", job)
    monitor("cont")
    for _ in range(60):
        await system.resume()
        if (job := (await state())["system"]["update"])["phase"] == "done":
            break
        await asyncio.sleep(5)
    check("its return is noticed", job["phase"] == "done", job)
    await sync.sync_server(sid)
    print([(p["proto"], p["state"], p["running"]) for p in (await state())["protocols"] if p["installed"]])
    await engine.dispose()


asyncio.run(main())
print(f"\n{len(failed)} failed" + "".join(f"\n- {f}" for f in failed))
sys.exit(bool(failed))
