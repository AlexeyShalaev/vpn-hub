"""dial: соединения, которые теряются целиком, отказ и тишина."""

from __future__ import annotations

import asyncio
import socket
import time

import pytest

import vpnhub.infra.dial as mod
from vpnhub.infra.dial import dial

pytestmark = pytest.mark.unit


@pytest.fixture
async def port():
    async def hold(reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
        await reader.read()
        writer.close()

    async with await asyncio.start_server(hold, "127.0.0.1", 0) as server:
        yield server.sockets[0].getsockname()[1]


@pytest.fixture
def lossy(monkeypatch):
    """Первые lost соединений молчат, как на плохом пути. Возвращает все открытые сокеты."""
    loop_class = type(asyncio.new_event_loop())
    real = loop_class.sock_connect
    sockets: list[socket.socket] = []

    def lose(lost: int) -> list[socket.socket]:
        async def connect(self, sock, address):
            sockets.append(sock)
            if len(sockets) <= lost:
                await asyncio.sleep(60)
            await real(self, sock, address)

        monkeypatch.setattr(loop_class, "sock_connect", connect)
        return sockets

    monkeypatch.setattr(mod, "GAP", 0.05)
    return lose


async def test_a_good_path_needs_one_attempt(port, lossy) -> None:
    sockets = lossy(0)
    dialed = await dial("127.0.0.1", port, 2)
    await asyncio.sleep(0.15)
    assert len(sockets) == 1
    assert dialed.lost == 0
    dialed.sock.close()


async def test_lost_connections_are_outrun_and_closed(port, lossy) -> None:
    sockets = lossy(3)
    dialed = await dial("127.0.0.1", port, 2)
    assert len(sockets) == 4
    assert dialed.sock is sockets[3]
    assert dialed.lost == 3
    assert dialed.latency_ms < 100  # ожидание прежних попыток сюда не входит
    assert [s.fileno() for s in sockets[:3]] == [-1, -1, -1]
    dialed.sock.close()


async def test_silence_ends_in_time_after_a_limited_number_of_attempts(port, lossy) -> None:
    sockets = lossy(100)
    start = time.monotonic()
    with pytest.raises(TimeoutError):
        await dial("127.0.0.1", port, 0.6)
    assert time.monotonic() - start < 1.5
    assert len(sockets) == mod.ATTEMPTS
    assert all(s.fileno() == -1 for s in sockets)


async def test_a_refusal_is_an_answer(port, lossy, monkeypatch) -> None:
    sockets = lossy(0)
    monkeypatch.setattr(mod, "GAP", 4)  # Windows сообщает об отказе только через 2 секунды
    server = await asyncio.start_server(lambda r, w: None, "127.0.0.1", 0)
    closed = server.sockets[0].getsockname()[1]
    server.close()
    await server.wait_closed()
    with pytest.raises(ConnectionRefusedError):
        await dial("127.0.0.1", closed, 5)
    assert len(sockets) == 1


async def test_a_cancelled_dial_leaves_nothing_open(port, lossy) -> None:
    sockets = lossy(100)
    task = asyncio.create_task(dial("127.0.0.1", port, 5))
    await asyncio.sleep(0.12)
    task.cancel()
    with pytest.raises(asyncio.CancelledError):
        await task
    assert sockets
    assert all(s.fileno() == -1 for s in sockets)
