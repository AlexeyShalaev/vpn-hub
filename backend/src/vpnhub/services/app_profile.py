"""What a self-configuring program (app or subscription link) should have, and what it already has.

One pass over the servers the user can reach gives every connection a state. The profile shows it, the
background worker adds the keys that are still missing, so the two can never disagree.
"""

from __future__ import annotations

import time
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any, Literal

from vpnhub.api.config import Settings
from vpnhub.core.errors import DomainError
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.link_list import MakeArtifact
from vpnhub.infra.provisioning.provisioners import ClientMaterial, ConfigArtifact
from vpnhub.infra.uow import Uow, UowTransaction
from vpnhub.services.access import effective_access
from vpnhub.services.configs import ConfigService
from vpnhub.services.limits import effective_byte_limit, over_limit, period_start, period_usage, used_clients
from vpnhub.services.provisioning import ProvisioningService

State = Literal["ready", "preparing", "suspended", "paused", "unavailable"]
# a server is as good as its best connection
_BEST: tuple[State, ...] = ("ready", "preparing", "suspended", "paused", "unavailable")

# The order the app tries protocols in: harder to block first, OpenVPN as the last resort.
PROTO_ORDER = (
    pc.XRAY.id,
    pc.XRAY_XHTTP.id,
    pc.HYSTERIA2.id,
    pc.AWG.id,
    pc.OUTLINE.id,
    pc.AWG_LEGACY.id,
    pc.OPENVPN.id,
)


@dataclass
class Connection:
    spec: pc.ProtoSpec
    port: str
    state: State
    reason: str | None = None  # stable code; the app has the texts
    core: dict[str, Any] | None = None
    artifact: MakeArtifact | None = None  # the same key as a link or a file; set together with `core`
    provisioner: Any = None  # set when the key has to be created

    @property
    def missing(self) -> bool:
        return self.provisioner is not None


@dataclass
class ServerState:
    server: m.Server
    received: int  # from the person, in this period
    sent: int
    limit: int | None
    connections: list[Connection] = field(default_factory=list)

    @property
    def used(self) -> int:
        return self.received + self.sent

    @property
    def state(self) -> State:
        return min((conn.state for conn in self.connections), key=_BEST.index)

    @property
    def reason(self) -> str | None:
        return next(conn.reason for conn in self.connections if conn.state == self.state)


# (server_id, proto_id) -> why the last attempt to create the key failed, None if it did not
FailureLookup = Callable[[str, str], str | None]


async def is_active(tx: UowTransaction, user: m.User | None) -> bool:
    """Same rule as a panel session: administrators always, everyone else only while active."""
    return user is not None and (user.status == "active" or await tx.admins.is_admin(user.id))


class AppProfile:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.prov = ProvisioningService(uow, settings)
        self.configs = ConfigService(uow, settings)

    async def inspect(
        self, tx: UowTransaction, device: m.Device, program: str, failure: FailureLookup
    ) -> list[ServerState]:
        access, _ = await effective_access(tx, device.user_id)
        limit = await effective_byte_limit(tx.session, device.user_id)
        out: list[ServerState] = []
        for server_id, vendors in access.items():
            server: m.Server | None = await tx.servers.get(server_id)
            if server is None or server.archived_at is not None:
                continue
            received, sent = await period_usage(
                tx.session, server_id, device.user_id, period_start(time.time(), server.billing_day)
            )
            view = ServerState(server, received, sent, limit)
            for sp in sorted(server.protocols, key=lambda p: _order(p.proto)):
                if sp.installed and sp.vendor in vendors and sp.proto in pc.PROTOCOLS:
                    view.connections.append(await self._connection(tx, device, program, view, sp, failure))
            if view.connections:
                out.append(view)
        out.sort(key=lambda v: (v.server.name.casefold(), v.server.id))
        return out

    async def _connection(
        self,
        tx: UowTransaction,
        device: m.Device,
        program: str,
        view: ServerState,
        sp: m.ServerProtocol,
        failure: FailureLookup,
    ) -> Connection:
        spec = pc.spec_by_id(sp.proto)
        server = view.server

        def state(value: State, reason: str | None = None) -> Connection:
            return Connection(spec, sp.port, value, reason)

        if sp.error_code == "awg_unsupported":
            return state("unavailable", "unsupported")
        config = self.configs.find_config(device, server.id, spec, program)
        if config is not None:
            if config.status == "paused":
                return state("paused")
            if config.status == "suspended":
                return state("suspended", "traffic_limit")
            try:
                loaded = self.prov.loaded_provisioner(sp)
                client = self.configs.client_from_config(config)
                core = loaded.build_core(server_ip=server.ip, port=sp.port, client=client)
            except (ProvisioningError, ValueError):
                return state("unavailable", "misconfigured")

            def artifact(name: str) -> ConfigArtifact:
                return loaded.build_artifact(server_ip=server.ip, port=sp.port, server_name=name, client=client)

            return Connection(spec, sp.port, "ready", core=core, artifact=artifact)

        # no key yet: can the Hub create one now?
        if self.configs.on_pause(device, server.id, spec):
            return state("paused")
        if view.limit is not None and view.used >= view.limit:
            return state("suspended", "traffic_limit")
        if over_limit(await used_clients(tx.session, sp), sp.max_clients):
            return state("unavailable", "config_limit")
        if server.protection_mode != "normal":
            return state("unavailable", "protected")
        if sp.state == "installing":
            return state("preparing", "updating")
        if not sp.running:
            return state("unavailable", "stopped")
        if not sp.material_encrypted:
            return state("unavailable", "misconfigured")
        try:
            provisioner = self.prov.loaded_provisioner(sp)
            # a dry run with placeholder keys: do not add a client whose settings could not be built
            provisioner.build_core(server_ip=server.ip, port=sp.port, client=_PLACEHOLDER[spec.kind])
        except (ProvisioningError, ValueError):
            return state("unavailable", "misconfigured")
        return Connection(spec, sp.port, "preparing", failure(server.id, spec.id), provisioner=provisioner)

    def creds(self, server: m.Server) -> Any:
        try:
            return self.prov.creds(server)
        except DomainError:
            return None


def _order(proto_id: str) -> int:
    return PROTO_ORDER.index(proto_id) if proto_id in PROTO_ORDER else len(PROTO_ORDER)


_PLACEHOLDER: dict[str, ClientMaterial] = {
    "wireguard": ClientMaterial(client_id="x", client_private_key="x", client_public_key="x", client_ip="10.8.1.2"),
    "xray": ClientMaterial(client_id="x"),
    "hysteria2": ClientMaterial(client_id="x", client_private_key="x"),
    "outline": ClientMaterial(client_id="x", client_private_key='{"method": "x", "password": "x"}'),
    "openvpn": ClientMaterial(client_id="x", client_private_key='{"priv": "x", "cert": "x"}'),
}
