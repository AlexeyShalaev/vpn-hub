"""The "Fix" button of a vendor with a partial failure: only the broken protocols are reinstalled."""

from __future__ import annotations

import pytest

from tests.factories.orm import make_server, make_user, seed
from vpnhub.infra.db.orm import models as m
from vpnhub.services.provisioning import ProvisioningService
from vpnhub.services.servers import ServerService

pytestmark = pytest.mark.integration


async def test_fix_reinstalls_only_the_failed_protocol(uow, settings, session_maker, monkeypatch) -> None:
    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+12025550171")
        srv = await make_server(s, owner_id=owner.id, status="online")
        s.add(m.ServerVpn(server_id=srv.id, type="amnezia", installed=True, running=True, port="443"))
        for proto, state, code in (("xray", "installed", None), ("awg", "error", "container_missing")):
            works = state == "installed"
            s.add(
                m.ServerProtocol(
                    server_id=srv.id,
                    vendor="amnezia",
                    proto=proto,
                    state=state,
                    installed=works,
                    running=works,
                    error_code=code,
                    material_encrypted="keys of the clients" if works else None,
                )
            )
    scheduled: list[tuple[str, ...]] = []

    async def no_ssh(self, server, fix_id):
        return None

    monkeypatch.setattr(ProvisioningService, "run_fix", no_ssh)
    monkeypatch.setattr(
        ProvisioningService,
        "schedule_install",
        lambda self, sid, vendor, proto_ids=None, **_: scheduled.append(
            self.resolve_proto_ids(vendor, tuple(proto_ids or ()))
        ),
    )

    await ServerService(uow, settings).apply_fix(owner.id, srv.id, "amnezia")

    assert scheduled == [("awg",)]
    async with uow.query() as tx:
        server = await tx.servers.get(srv.id)
        states = {p.proto: (p.state, p.installed, p.running) for p in server.protocols}
    # the working protocol keeps serving its clients; protocols nobody chose are not added
    assert states == {"xray": ("installed", True, True), "awg": ("installing", False, False)}
