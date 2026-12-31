"""Update and spare ports of Hysteria2, tried on a virtual machine (tools/server-safety/vm.sh) with real programs.

  trial.py <work dir of vm.sh> old   installs Hysteria2 the way of the release whose code is on PYTHONPATH
  trial.py <work dir of vm.sh>       the rest, with the real services of the hub

The work dir also holds the programs `mihomo` (the core of the app), `hysteria-old` and `hysteria-new` (the official
client). DATABASE_URL points to an empty PostgreSQL database.
"""

import asyncio
import contextlib
import json
import re
import subprocess
import sys
import threading
import time
from collections.abc import AsyncIterator, Iterator
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import yaml

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.provisioners.base import ClientMaterial
from vpnhub.infra.provisioning.provisioners.hysteria2 import HysteriaProvisioner
from vpnhub.infra.provisioning.ssh import ServerCreds, SshClient

HOST, HERE = "10.77.0.2", "10.77.0.1"
WORK = Path(sys.argv[1])
KEY = (WORK / "key").read_text()
SPEC = pc.HYSTERIA2
RUN = "sudo /usr/local/sbin/vpnhub-hysteria-ports"
FAKE_NFT = "/usr/local/sbin/nft"
WEB, SOCKS = 18080, 17890
failed: list[str] = []


def check(what: str, ok: object, note: object = "") -> None:
    print(f"{'ok  ' if ok else 'FAIL'} {what}" + (f": {note}" if note != "" else ""), flush=True)
    if not ok:
        failed.append(what)


def ssh() -> SshClient:
    return SshClient(ServerCreds(HOST, 22, "owner", "key", KEY))


async def sh(command: str) -> str:
    async with ssh() as s:
        return (await s.run(command)).output.strip()


async def old_way() -> None:
    async with ssh() as s:
        hysteria = HysteriaProvisioner(SPEC)
        await hysteria.install(s, HOST, "443")
        await hysteria.enable_stats(s)
    print(await sh(f"sudo docker exec {SPEC.container} hysteria version | grep -i version; sudo docker ps"))


class Web(BaseHTTPRequestHandler):
    """A site on this machine: says who has come, and on /slow it talks for 25 seconds."""

    def do_GET(self) -> None:
        self.send_response(200)
        self.end_headers()
        if self.path == "/slow":
            for _ in range(250):
                self.wfile.write(b"x" * 20000)
                time.sleep(0.1)
        else:
            self.wfile.write(self.client_address[0].encode())

    def log_message(self, *_: object) -> None: ...


def curl(path: str = "/", limit: int = 10) -> str:
    """Through the program that runs now. The server itself comes to the site, so it sees the address of the server."""
    done = subprocess.run(
        ["curl", "-sS", "-m", str(limit), "-x", f"socks5h://127.0.0.1:{SOCKS}", f"http://{HERE}:{WEB}{path}"],
        capture_output=True, check=False,
    )  # fmt: skip
    return done.stdout.decode() if done.returncode == 0 else f"({done.returncode}) {done.stderr.decode().strip()}"


@contextlib.contextmanager
def program(*command: str, settings: dict) -> Iterator[None]:
    """A VPN program with a SOCKS port."""
    (home := WORK / "home").mkdir(exist_ok=True)
    (file := home / "config.yaml").write_text(yaml.safe_dump(settings))
    log = (home / "log").open("w")
    process = subprocess.Popen(
        [str(WORK / command[0]), *command[1:], str(file)], cwd=home, stdout=log, stderr=subprocess.STDOUT
    )
    try:
        time.sleep(2)
        yield
    finally:
        process.terminate()
        process.wait(10)


def core(connection: dict, hop: int | None = None) -> contextlib.AbstractContextManager[None]:
    """The core of the app with exactly what the hub gives out."""
    proxy = {"name": "hub", **connection}
    if hop:
        proxy["hop-interval"] = hop
    settings = {"socks-port": SOCKS, "log-level": "debug", "proxies": [proxy], "rules": ["MATCH,hub"]}
    return program("mihomo", "-d", str(WORK / "home"), "-f", settings=settings)


def official(name: str, link: str) -> contextlib.AbstractContextManager[None]:
    # this client also looks for a public certificate unless told not to; the fingerprint from the link stays in force
    settings = {"server": link, "tls": {"insecure": True}, "socks5": {"listen": f"127.0.0.1:{SOCKS}"}}
    return program(name, "client", "-c", settings=settings)


def works(what: str, running: contextlib.AbstractContextManager[None], expected: bool = True) -> None:
    with running:
        for _ in range(5):
            if came := (said := curl()) == HOST:
                break
            time.sleep(1)
    check(what, came is expected, said)
    if came is not expected:
        print((WORK / "home" / "log").read_text()[-1500:])


def ports_used(during: contextlib.AbstractContextManager[None]) -> tuple[list[int], int]:
    """UDP ports of the server that a long download went through, in order, and how much of it came."""
    dump = subprocess.Popen(
        ["sudo", "tcpdump", "-nni", "trial0", "-l", "-Q", "out", f"udp and src host {HERE} and dst host {HOST}"],
        stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True,
    )  # fmt: skip
    seen: list[int] = []

    def read() -> None:
        for line in dump.stdout or ():
            if (m := re.search(r"> [\d.]+\.(\d+):", line)) and int(m[1]) not in seen:
                seen.append(int(m[1]))

    reader = threading.Thread(target=read, daemon=True)
    reader.start()
    time.sleep(1)
    with during:
        size = len(curl("/slow", 60))
    subprocess.run(["sudo", "pkill", "tcpdump"], check=False)
    reader.join(5)
    return seen, size


async def main() -> None:
    # here, because the code of the earlier release, which runs the first part, has not all of it
    from sqlalchemy.ext.asyncio import async_sessionmaker, create_async_engine

    from vpnhub.api.config import Settings
    from vpnhub.infra import hysteria_probe
    from vpnhub.infra.db.orm import models as m
    from vpnhub.infra.provisioning import templates
    from vpnhub.infra.uow import build_uow
    from vpnhub.services.provisioning import ProvisioningService
    from vpnhub.services.server_access import ServerAccessService
    from vpnhub.services.servers import ServerService
    from vpnhub.services.sync import SyncService

    settings = Settings(monitor_timeout=5.0)
    engine = create_async_engine(settings.database_url)
    uow = build_uow(async_sessionmaker(engine, expire_on_commit=False))
    prov = ProvisioningService(uow, settings)
    servers, sync, access = (cls(uow, settings) for cls in (ServerService, SyncService, ServerAccessService))
    async with uow.transaction() as tx:
        owner = m.User(phone="+70000000000", name="Owner", password_hash="-", status="active")
        tx.session.add(owner)
        await tx.session.flush()
        uid = owner.id
        tx.session.add(device := m.Device(user_id=uid, name="Laptop", platform="linux"))
        await tx.session.flush()
        did = device.id
    new = {"name": "Trial", "ip": HOST, "location": "Here", "sshUser": "owner", "auth": "key", "secret": KEY}
    sid = (await servers.create(uid, new))["id"]

    async def rows() -> tuple[m.Server, m.ServerProtocol]:
        async with uow.query() as tx:
            server = await tx.servers.get(sid)
            return server, next(p for p in server.protocols if p.proto == SPEC.id)

    async def given(client: ClientMaterial) -> tuple[dict, str]:
        """What the app and the other programs get for this person now."""
        server, sp = await rows()
        connection = prov.loaded_provisioner(sp).build_core(server_ip=server.ip, port=sp.port, client=client)
        return connection, prov.build_artifact(server, sp, client).conf_text

    async def finished() -> m.ServerProtocol:
        started = time.monotonic()
        while (sp := (await rows())[1]).state == "installing" and time.monotonic() - started < 900:
            await asyncio.sleep(1)
        print(f"{time.monotonic() - started:.0f} s: {sp.state}, {sp.image_version}, {sp.error}", flush=True)
        return sp

    async def spare() -> dict | None:
        return (await access.vpn_advanced(uid, sid, SPEC.vendor))["protocols"][0]["sparePorts"]

    async def seen(port: int = 443) -> bool:
        obfs = prov.loaded_provisioner((await rows())[1]).material.hysteria_obfs_password
        return bool(await hysteria_probe.spare_ports_open(HOST, port, f"{port}-{port}", obfs, attempts=1, timeout=0.4))

    @contextlib.asynccontextmanager
    async def outage(what: str, limit: float) -> AsyncIterator[None]:
        longest, stop = 0.0, False

        async def watch() -> None:
            nonlocal longest
            last = time.monotonic()
            while not stop:
                if await seen():
                    longest, last = max(longest, time.monotonic() - last), time.monotonic()
                await asyncio.sleep(0.2)

        task = asyncio.create_task(watch())
        yield
        await asyncio.sleep(2)
        stop = True
        await task
        check(f"{what}: people were without it for a short time", 0 < longest < limit, f"{longest:.1f} s")

    print("== a server of the previous release", flush=True)
    await servers.check(uid, sid)
    await sync.sync_server(sid)
    server, sp = await rows()
    check(
        "found by the hub", sp.state == "installed" and sp.image_version == "v2.6.2", f"{sp.state} {sp.image_version}"
    )
    people = [await prov.add_client(server, sp, name) for name in ("anna", "boris")]
    async with uow.transaction() as tx:
        for person, status in zip(people, ("active", "paused"), strict=True):
            tx.session.add(
                m.DeviceConfig(
                    device_id=did,
                    server_id=sid,
                    vpn_type=SPEC.vendor,
                    proto=SPEC.label,
                    client_id=person.client_id,
                    status=status,
                )
            )
    await prov.suspend_configs([(sid, SPEC.label, people[1])])
    anna, boris = people
    (old_core, old_link), (paused_core, _) = await given(anna), await given(boris)
    check("nothing about spare ports", "ports" not in old_core and "mport" not in old_link)
    works("the app, old server", core(old_core))
    works("the official client 2.6.2, old server", official("hysteria-old", old_link))
    works("a paused person does not get in", core(paused_core), expected=False)
    await sync.sync_server(sid)
    check("a sync changes nothing on it", await given(anna) == (old_core, old_link))
    check("and opens nothing", not await sh("ls /usr/local/sbin/vpnhub-hysteria-ports 2>/dev/null"))
    state = f"sudo docker exec {SPEC.container} sh -c 'cd {pc.HYSTERIA2_STATE_DIR}; sha256sum *'"
    files = await sh(state)

    print("== the update button", flush=True)
    async with outage("update", 15):
        await servers.update_protocol(uid, sid, SPEC.id)
        sp = await finished()
    check("updated", sp.state == "installed" and sp.image_version == "v2.14.1", f"{sp.state} {sp.image_version}")
    check("every file of its state is the same", await sh(state) == files)
    left = await sh("ls -d /opt/amnezia/*-hub-restore 2>/dev/null; sudo docker images -qf dangling=true --no-trunc")
    check("no copies are left", not left, left)
    check("the owner sees the range", await spare() == {"range": "20000-20999", "open": True}, await spare())
    works("the old settings of the app", core(old_core))
    works("the old link, official client 2.6.2", official("hysteria-old", old_link))
    works("the old link, official client 2.14.1", official("hysteria-new", old_link))
    works("the paused person still does not get in", core(paused_core), expected=False)
    new_core, new_link = await given(anna)
    print(json.dumps({**new_core, "password": "-", "obfs-password": "-"}))
    check(
        "new settings: the same and the ports",
        new_core == {**old_core, "ports": "20000-20999", "hop-interval": 30}
        and new_link.replace("&mport=20000-20999", "") == old_link != new_link,
    )
    works("the new link, official client 2.14.1", official("hysteria-new", new_link))
    used, size = await asyncio.to_thread(ports_used, core(new_core, hop=5))
    check("one download goes on through several ports", len(used) >= 4 and size == 5_000_000, f"{used}, {size} bytes")
    check("all of them are spare", used and all(20000 <= p <= 20999 for p in used))
    await sync.sync_server(sid)
    async with uow.query() as tx:
        device = await tx.session.get(m.Device, did)
        statuses = {c.client_id: c.status for c in device.configs}
    check("the hub kept both people", statuses == {anna.client_id: "active", boris.client_id: "paused"}, statuses)

    async def hopping(when: str) -> None:
        works(f"{when}: spare ports work", core(new_core))
        rules = await sh("sudo nft list table ip vpnhub_hysteria 2>&1; sudo iptables -t nat -S PREROUTING")
        check(f"{when}: there is one rule", len(re.findall(r"20000[-:]20999", rules)) == 1, rules)

    print("== the rule stays", flush=True)
    await hopping("after the update")
    async with ssh() as s:
        for _ in range(2):
            await HysteriaProvisioner(SPEC).open_ports(s, HOST, "443")
    await hopping("opened twice more")
    await sh(f"sudo docker restart {SPEC.container}")
    await hopping("after a restart of the container")
    await sh("sudo systemctl restart docker")
    await asyncio.sleep(10)
    await hopping("after a restart of Docker")
    boot = await sh("cat /proc/sys/kernel/random/boot_id")
    with contextlib.suppress(Exception):
        await sh("sudo reboot")
    for _ in range(60):
        await asyncio.sleep(3)
        with contextlib.suppress(Exception):
            if await sh("cat /proc/sys/kernel/random/boot_id") not in ("", boot):
                break
    await asyncio.sleep(15)
    await hopping("after a restart of the server")

    print("== the rule is cleared by somebody", flush=True)
    await sh(f"{RUN} remove")
    works("without the rule there is nothing there", core(new_core), expected=False)
    works("the main port works", core(old_core))
    await sync.sync_server(sid)
    await hopping("after a sync")
    if await sh("systemctl cat nftables >/dev/null 2>&1 && echo yes") == "yes":
        await sh("sudo systemctl restart nftables && sudo systemctl restart docker")
        await asyncio.sleep(10)
        await hopping("after a restart of nftables")

    print("== the firewall of the hosting", flush=True)
    wall = ["OUTPUT", "-d", HOST, "-p", "udp", "--dport", "20000:20999", "-j", "DROP"]
    subprocess.run(["sudo", "iptables", "-I", *wall], check=True)
    await sync.sync_server(sid)
    check("closed ports are not given out", await given(anna) == (old_core, old_link))
    check("and the owner is told", await spare() == {"range": "20000-20999", "open": False}, await spare())
    works("the main port works", core((await given(anna))[0]))
    subprocess.run(["sudo", "iptables", "-D", *wall], check=True)
    await sync.sync_server(sid)
    check("open again: given out again", await given(anna) == (new_core, new_link))

    print("== without nft: iptables", flush=True)
    await sh(f"{RUN} remove; printf '#!/bin/sh\\nexit 1\\n' | sudo tee {FAKE_NFT}; sudo chmod +x {FAKE_NFT}")
    await sh(f"{RUN}; {RUN}")
    print(await sh("sudo iptables --version; sudo iptables -t nat -S PREROUTING"))
    await hopping("iptables")
    await sync.sync_server(sid)
    check("iptables: the hub sees it", await given(anna) == (new_core, new_link))
    await sh(f"sudo rm {FAKE_NFT}; {RUN}")
    await hopping("nft again")

    print("== a new version that does not start", flush=True)
    load = templates.load_protocol

    def broken(folder: str, name: str) -> str:
        spoil = "\nRUN printf '#!/bin/sh\\nexit 1\\n' > /usr/bin/hysteria\n" if name == "Dockerfile" else ""
        return load(folder, name) + spoil

    templates.load_protocol = broken
    revision = (await rows())[0].protection_revision
    async with outage("failed update", 30):
        await prov._rebuild_one(sid, SPEC.id, None, revision=revision)
    templates.load_protocol = load
    sp = (await rows())[1]
    check("the owner is told", (sp.state, sp.error_code) == ("error", "rebuild_not_started"), sp.error)
    check("the working version is back", sp.running and await sh(state) == files)
    await hopping("after the failure")
    await sync.sync_server(sid)
    check("the next sync sees a working protocol", (await rows())[1].state == "installed")

    print("== removal", flush=True)
    await servers.vpn_op(uid, sid, SPEC.vendor, "remove")
    left = await sh(
        "sudo nft list table ip vpnhub_hysteria 2>/dev/null; sudo iptables -t nat -S PREROUTING | grep 20000; "
        "ls /usr/local/sbin/vpnhub-hysteria-ports /etc/systemd/system/*/vpnhub-hysteria-ports.service "
        "/etc/systemd/system/vpnhub-hysteria-ports.service 2>/dev/null"
    )
    check("no traces of the range", not left, left)

    print("== a new installation where the first range is taken", flush=True)
    hold = "import socket,time;s=socket.socket(2,2);s.bind((str(),20500));time.sleep(9999)"
    await sh(f'sudo systemd-run python3 -c "{hold}"')
    await servers.vpn_op(uid, sid, SPEC.vendor, "install", [SPEC.id])
    sp = await finished()
    check("installed", sp.state == "installed", sp.error or sp.state)
    server, sp = await rows()
    vera = await prov.add_client(server, sp, "vera")
    connection, link = await given(vera)
    # A program of the server may hold a random port of the next range, then it is one of those after it.
    ports = connection.get("ports", "")
    check("another range", re.fullmatch(r"(2[1-9]|[34]\d)000-(?:\1)999", ports) is not None, ports)
    works("the app, new server", core(connection))
    works("the official client 2.6.2, new server", official("hysteria-old", link))
    await engine.dispose()


if sys.argv[2:] == ["old"]:
    asyncio.run(old_way())
else:
    site = ThreadingHTTPServer((HERE, WEB), Web)
    threading.Thread(target=site.serve_forever, daemon=True).start()
    asyncio.run(main())
    print(f"\n{len(failed)} failed" + "".join(f"\n- {f}" for f in failed))
    sys.exit(bool(failed))
