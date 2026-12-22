"""In-process gate between client operations on a container and the replacement of that container.

A rebuild copies the container state to the host, swaps the container and copies the state back. A
client operation overlapping the swap would be lost: a new peer is missing from the copy, a revoked one
comes back, a pause rule stays in the old network namespace. The database state "installing" refuses
operations that start later, but not those that passed the check just before it was set.

Operations of any kind may overlap each other (the provisioners serialise config writes themselves).
A rebuild first closes the gate, then waits for the operations inside to finish, database write
included. Hub runs one process, so module-level state is enough (see also _CONF_LOCKS, _CHAIN_LOCKS).
"""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator, Iterable, Iterator
from contextlib import asynccontextmanager, contextmanager

from vpnhub.core.errors import BadRequest

# Longer than any healthy SSH operation; a dead connection is dropped by SSH keepalive before that.
DRAIN_TIMEOUT = 180.0


class ProtocolBusy(BadRequest):
    """The container is being replaced: the operation did not start."""

    def __init__(self) -> None:
        super().__init__(key="server.protocol_busy")


class _Gate:
    def __init__(self) -> None:
        self.active = 0
        self.closed = False
        self.swaps = 0
        self.idle = asyncio.Event()
        self.idle.set()


# Bounded by servers x protocols, like _SERVER_SYNC_LOCKS.
_GATES: dict[tuple[str, str], _Gate] = {}


def _gate(server_id: str, proto_id: str) -> _Gate:
    return _GATES.setdefault((server_id, proto_id), _Gate())


@contextmanager
def client_operation(server_id: str, proto_ids: Iterable[str]) -> Iterator[None]:
    """Hold off container replacement until the block ends. Raises ProtocolBusy if one is running.

    Keep the SSH change and the database write that records it inside one block. Blocks may nest.
    """
    gates = [_gate(server_id, pid) for pid in set(proto_ids)]
    if any(gate.closed for gate in gates):
        raise ProtocolBusy
    for gate in gates:
        gate.active += 1
        gate.idle.clear()
    try:
        yield
    finally:
        for gate in gates:
            gate.active -= 1
            if not gate.active:
                gate.idle.set()


@asynccontextmanager
async def container_swap(server_id: str, proto_id: str, timeout: float = DRAIN_TIMEOUT) -> AsyncIterator[bool]:
    """Refuse new client operations for the whole block and wait for those already running.

    Yields False when they did not finish in time: the container must not be replaced then.
    """
    gate = _gate(server_id, proto_id)
    gate.closed = True
    try:
        try:
            async with asyncio.timeout(timeout):
                await gate.idle.wait()
        except TimeoutError:
            yield False
        else:
            gate.swaps += 1
            yield True
    finally:
        gate.closed = False


def swap_mark(server_id: str, proto_id: str) -> int | None:
    """Changes whenever the container is replaced; None while a replacement is running.

    Sync compares the marks taken before reading the server and before saving: an observation that
    overlapped a swap may have seen no container at all and must not be stored.
    """
    gate = _gate(server_id, proto_id)
    return None if gate.closed else gate.swaps
