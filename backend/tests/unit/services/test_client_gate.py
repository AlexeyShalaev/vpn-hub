"""The gate between client operations and container replacement (no SSH, no database)."""

from __future__ import annotations

import asyncio
import uuid

import pytest

from vpnhub.services.client_gate import ProtocolBusy, client_operation, container_swap, swap_mark

pytestmark = pytest.mark.unit


@pytest.fixture
def sid() -> str:
    return uuid.uuid4().hex  # gates are module-level: a fresh server per test


async def test_swap_waits_for_running_operations_and_refuses_new_ones(sid: str) -> None:
    order: list[str] = []
    release = asyncio.Event()
    started = asyncio.Event()

    async def operation() -> None:
        with client_operation(sid, ["awg", "xray"]):
            started.set()
            await release.wait()
            with client_operation(sid, ["xray"]):  # nested blocks count separately
                order.append("saved")

    async def swap() -> None:
        async with container_swap(sid, "awg") as drained:
            assert drained
            order.append("swapped")

    running = asyncio.create_task(operation())
    await started.wait()
    swapping = asyncio.create_task(swap())
    await asyncio.sleep(0)
    with pytest.raises(ProtocolBusy) as error, client_operation(sid, ["awg"]):
        pass
    assert error.value.key == "server.protocol_busy"
    with client_operation(sid, ["awg_legacy"]), client_operation("other", ["awg"]):
        pass  # other containers are not affected
    release.set()
    await asyncio.gather(running, swapping)
    assert order == ["saved", "swapped"]
    with client_operation(sid, ["awg"]):
        pass


async def test_refused_operation_leaves_no_trace_on_open_gates(sid: str) -> None:
    async with container_swap(sid, "awg"):
        with pytest.raises(ProtocolBusy), client_operation(sid, ["xray", "awg"]):
            pass
        async with container_swap(sid, "xray", timeout=0.05) as drained:
            assert drained


async def test_stuck_operation_blocks_the_swap_and_the_gate_reopens(sid: str) -> None:
    with client_operation(sid, ["awg"]):
        before = swap_mark(sid, "awg")
        async with container_swap(sid, "awg", timeout=0.01) as drained:
            assert drained is False
            assert swap_mark(sid, "awg") is None
        assert swap_mark(sid, "awg") == before  # nothing was replaced


async def test_mark_changes_with_every_swap_even_a_failed_one(sid: str) -> None:
    before = swap_mark(sid, "awg")
    with pytest.raises(RuntimeError):
        async with container_swap(sid, "awg"):
            raise RuntimeError("rebuild failed")
    assert swap_mark(sid, "awg") not in (None, before)
    with client_operation(sid, ["awg"]):
        pass


async def test_operation_releases_the_gate_when_cancelled(sid: str) -> None:
    async def operation() -> None:
        with client_operation(sid, ["awg"]):
            await asyncio.Event().wait()

    task = asyncio.create_task(operation())
    await asyncio.sleep(0)
    task.cancel()
    await asyncio.gather(task, return_exceptions=True)
    async with container_swap(sid, "awg", timeout=0.05) as drained:
        assert drained
