"""The system of a server: facts, protection, update with a restart. The server is a small simulation."""

from __future__ import annotations

import asyncio

import pytest
from sqlalchemy import select

import vpnhub.services.server_system as mod
import vpnhub.services.sync as sync_mod
from tests.factories.orm import make_server, make_server_protocol, make_user, seed
from vpnhub.core.errors import BadRequest
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.infra.provisioning import hostsystem
from vpnhub.infra.provisioning.ssh import SshError, SshResult
from vpnhub.services.server_system import ServerSystemService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration

OLD, NEW = "6.8.0-139-generic", "6.8.0-149-generic"


class FakeServer:
    """One Ubuntu server with Xray (works) and Hysteria2 (stopped by the owner)."""

    def __init__(self) -> None:
        self.boots = 1
        self.kernel = self.installed = OLD
        self.away = 0  # connections that fail; after the last one the server is up again
        self.comes_back = True
        self.guard = False
        self.boxes = {"amnezia-xray": True, "amnezia-hysteria2": False}
        self.result = "ready"
        self.log = ""
        self.commands: list[str] = []

    def reboot(self) -> None:
        self.boots += 1
        self.kernel = self.installed
        self.boxes = dict.fromkeys(self.boxes, True)  # --restart always forgets `docker stop`
        self.away = 3 if self.comes_back else 10**9

    def run(self, command: str) -> str:
        self.commands.append(command)
        if "VPNHUB_INSPECT" in command:
            return (
                f"OS_ID=ubuntu\nOS_NAME=Ubuntu 24.04 LTS\nKERNEL={self.kernel}\nKERNEL_BUILD=#1-Ubuntu\n"
                f"KERNEL_INSTALLED={self.installed}\nBOOT_ID=boot-{self.boots}\nAPT=1\nSYSTEMD=1\n"
                f"GUARD={int(self.guard)}\n"
            )
        if "VPNHUB_PACKAGES" in command:
            return "UPDATES=3\nSECURITY_UPDATES=2\n" + ("" if self.installed == NEW else f"KERNEL_OFFERED={NEW}\n")
        if "VPNHUB_GUARD" in command:
            self.guard = True
            return "FIX_GUARD_OK"
        if "--unit=vpnhub-update" in command and self.result == "ready":
            self.installed = NEW
        if "update.status" in command and "cat >" not in command:
            return self.result
        if "update.log" in command and "tail" in command:
            return self.log
        if "is-active" in command:
            return "active"
        if "boot_id" in command:
            return f"boot-{self.boots}"
        if "systemctl reboot" in command:
            self.reboot()
        for box, runs in self.boxes.items():
            if f"docker stop {box}" in command:
                self.boxes[box] = False
            if "docker inspect" in command and box in command.split():
                return "true\nxray\nhysteria\neth0\n" if runs else "false\n"
        return ""


@pytest.fixture
def fake(monkeypatch) -> FakeServer:
    server = FakeServer()

    class Ssh:
        def __init__(self, creds, *, connect_timeout=20.0):
            pass

        async def __aenter__(self):
            if server.away:
                server.away -= 1
                raise SshError("down")
            return self

        async def __aexit__(self, *exc):
            return False

        async def run(self, command, *, stdin=None):
            return SshResult(server.run(command), "", 0)

        run_script = run

    async def port_opens(host, port, timeout):
        return ProbeResult(server.boxes["amnezia-xray"], 1, "")

    async def synced(self, sid):
        return {"reachable": True}

    monkeypatch.setattr(mod, "SshClient", Ssh)
    monkeypatch.setattr("vpnhub.services.provisioning.SshClient", Ssh)
    monkeypatch.setattr(mod, "probe_tcp", port_opens)
    monkeypatch.setattr(mod, "POLL_SECONDS", 0)
    monkeypatch.setattr(sync_mod.SyncService, "sync_server", synced)
    monkeypatch.setattr(hostsystem, "own_boot_id", lambda: "the hub")
    return server


@pytest.fixture
async def ids(session_maker) -> tuple[str, str]:
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+12025550190", name="Owner")
        server = await make_server(s, owner_id=owner.id, status="online")
        for vendor, proto in (("amnezia", "xray"), ("hysteria2", "hysteria2")):
            await make_server_protocol(
                s, server_id=server.id, proto=proto, vendor=vendor, state="installed", installed=True, running=True
            )
        phone = m.Device(user_id=owner.id, name="Phone", platform="android")
        s.add(phone)
        await s.flush()
        s.add(m.DeviceConfig(device_id=phone.id, server_id=server.id, vpn_type="amnezia", proto="VLESS"))
    return owner.id, server.id


async def _finished(svc: ServerSystemService, owner: str, sid: str) -> dict:
    while mod._running:
        await asyncio.sleep(0.01)
    return (await svc.servers.get(owner, sid))["system"]


async def test_facts_and_protection(uow, settings, fake, ids) -> None:
    owner, sid = ids
    svc = ServerSystemService(uow, settings)
    system = (await svc.check(owner, sid))["system"]
    assert (system["kernelState"], system["guard"], system["kernelOffered"]) == ("vulnerable", False, NEW)
    assert system["securityUpdates"] == 2

    system = (await svc.protect(owner, sid))["system"]
    assert (system["kernelState"], system["guard"]) == ("vulnerable", True)


async def test_package_lists_are_read_once_a_day(uow, settings, fake, ids) -> None:
    svc = ServerSystemService(uow, settings)
    for _ in range(3):
        await svc.refresh(ids[1])
    assert sum("VPNHUB_PACKAGES" in c for c in fake.commands) == 1
    fake.reboot()
    fake.away = 0
    await svc.refresh(ids[1])  # somebody has restarted it: maybe after an update by hand
    assert sum("VPNHUB_PACKAGES" in c for c in fake.commands) == 2


async def test_update_restarts_and_checks(uow, settings, fake, ids, session_maker) -> None:
    owner, sid = ids
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    preview = await svc.update_preview(owner, sid)
    assert (preview["people"], preview["blocker"]) == ([{"name": "Owner", "devices": 1}], None)

    with pytest.raises(BadRequest):
        await svc.start_update(owner, sid, confirmed=False)
    started = (await svc.start_update(owner, sid, confirmed=True))["system"]["update"]
    assert started["phase"] == "updating"
    with pytest.raises(BadRequest):  # nothing else touches the server meanwhile
        await ServerService(uow, settings).protocol_op(owner, sid, "xray", "stop")

    system = await _finished(svc, owner, sid)
    assert (system["update"]["phase"], system["update"]["code"]) == ("done", None)
    assert (system["kernel"], system["kernelState"], system["rebootPending"]) == (NEW, "fixed", False)
    assert fake.boots == 2
    assert fake.boxes == {"amnezia-xray": True, "amnezia-hysteria2": False}  # what was stopped stays stopped
    async with session_maker() as s:
        windows = list(await s.scalars(select(m.ServerMaintenanceWindow)))
    assert len(windows) == 1
    assert windows[0].ends_at <= system["update"]["finishedAt"] + 1


async def test_failed_packages_do_not_restart(uow, settings, fake, ids) -> None:
    owner, sid = ids
    fake.result, fake.log = "error packages", "Get:1 ...\nE: Sub-process /usr/bin/dpkg returned an error code (1)"
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    await svc.start_update(owner, sid, confirmed=True)
    update = (await _finished(svc, owner, sid))["update"]
    assert (update["phase"], update["code"]) == ("error", "packages")
    assert "dpkg returned an error" in update["detail"]
    assert fake.boots == 1


async def test_the_proxy_for_telegram_is_looked_at_too(uow, settings, fake, ids, session_maker, monkeypatch) -> None:
    owner, sid = ids
    async with seed(session_maker) as s:
        s.add(m.TelegramProxy(server_id=sid, state="installing", site="example.com", idle_secret_encrypted="x"))
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    with pytest.raises(BadRequest, match="Telegram"):
        await svc.start_update(owner, sid, confirmed=True)

    async with seed(session_maker) as s:
        proxy = await s.get(m.TelegramProxy, sid)
        proxy.state, proxy.port = "installed", 2053
    fake.boxes["vpnhub-telegram"] = True
    works, broken = fake.run, "docker exec vpnhub-telegram"
    monkeypatch.setattr(fake, "run", lambda c: "true\ntelemt\n" if broken in c and fake.boots == 1 else works(c))
    monkeypatch.setattr(mod, "CHECK_TIMEOUT", 0.1)
    await svc.start_update(owner, sid, confirmed=True)
    update = (await _finished(svc, owner, sid))["update"]
    assert (update["code"], update["detail"]) == ("protocols_down", "telegram")


async def test_server_that_does_not_come_back(uow, settings, fake, ids, monkeypatch) -> None:
    owner, sid = ids
    fake.comes_back = False
    monkeypatch.setattr(mod, "RESTART_TIMEOUT", 0.1)
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    await svc.start_update(owner, sid, confirmed=True)
    assert (await _finished(svc, owner, sid))["update"]["code"] == "not_back"
    await svc.resume()
    assert (await _finished(svc, owner, sid))["update"]["code"] == "not_back"

    fake.away = 0  # the hoster has switched it on
    await svc.resume()
    system = await _finished(svc, owner, sid)
    assert (system["update"]["phase"], system["kernelState"], fake.boots) == ("done", "fixed", 2)


async def test_update_goes_on_after_a_restart_of_the_hub(uow, settings, fake, ids, session_maker) -> None:
    owner, sid = ids
    fake.installed = NEW
    async with session_maker() as s:
        server = await s.get(m.Server, sid)
        server.system_update = {
            "phase": "restarting",
            "startedAt": mod.time.time(),
            "restartAt": mod.time.time(),
            "bootId": "boot-1",
            "kernel": OLD,
            "before": {"xray": "answers"},
        }
        await s.commit()
    svc = ServerSystemService(uow, settings)
    await svc.resume()
    assert (await _finished(svc, owner, sid))["update"]["phase"] == "done"
    assert fake.boots == 2


async def test_dead_protocol_after_the_restart_is_named(uow, settings, fake, ids, monkeypatch) -> None:
    owner, sid = ids
    monkeypatch.setattr(mod, "CHECK_TIMEOUT", 0)
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    reboot = fake.reboot

    def without_xray() -> None:
        reboot()
        fake.boxes["amnezia-xray"] = False

    monkeypatch.setattr(fake, "reboot", without_xray)
    await svc.start_update(owner, sid, confirmed=True)
    update = (await _finished(svc, owner, sid))["update"]
    assert (update["phase"], update["code"], update["detail"]) == ("error", "protocols_down", "xray")


async def test_hub_never_restarts_its_own_machine(uow, settings, fake, ids, monkeypatch) -> None:
    owner, sid = ids
    monkeypatch.setattr(hostsystem, "own_boot_id", lambda: "boot-1")
    svc = ServerSystemService(uow, settings)
    await svc.refresh(sid)
    with pytest.raises(BadRequest):
        await svc.start_update(owner, sid, confirmed=True)
    assert fake.boots == 1
