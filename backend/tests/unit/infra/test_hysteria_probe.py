"""The knock on the UDP ports of Hysteria2, against a server on this machine that reads the packets as RFC 9000 says."""

from __future__ import annotations

import asyncio
import hashlib
import socket
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager

import pytest

from vpnhub.infra import hysteria_probe

pytestmark = pytest.mark.unit

PASSWORD = "0123456789abcdef"


def _xor(password: str, packet: bytes) -> bytes:
    key = hashlib.blake2b(password.encode() + packet[:8], digest_size=32).digest()
    return bytes(b ^ key[i % len(key)] for i, b in enumerate(packet[8:]))


class _Server(asyncio.DatagramProtocol):
    """Answers a first packet of an unknown version like quic-go; `lose` first packets do not arrive."""

    def __init__(self, password: str, lose: int = 0) -> None:
        self.password, self.lose, self.seen = password, lose, 0

    def connection_made(self, transport: asyncio.DatagramTransport) -> None:  # type: ignore[override]
        self.transport = transport

    def datagram_received(self, data: bytes, addr: tuple[str, int]) -> None:
        self.seen += 1
        packet = _xor(self.password, data)
        if self.seen <= self.lose or not packet[0] & 0x80 or len(packet) < 1200 or packet[1:5] == b"\0\0\0\1":
            return
        to = packet[6 : 6 + packet[5]]
        at = 6 + packet[5]
        back = packet[at + 1 : at + 1 + packet[at]]
        # Version Negotiation: version 0, then their id first, then ours, then what this server speaks
        answer = b"\x80\0\0\0\0" + bytes([len(back)]) + back + bytes([len(to)]) + to + b"\0\0\0\1\x6b\x33\x43\xcf"
        salt = b"saltsalt"
        self.transport.sendto(salt + _xor(self.password, salt + answer), addr)


@asynccontextmanager
async def _listening(password: str = PASSWORD, lose: int = 0) -> AsyncIterator[int]:
    transport, _ = await asyncio.get_running_loop().create_datagram_endpoint(
        lambda: _Server(password, lose), local_addr=("127.0.0.1", 0)
    )
    try:
        yield transport.get_extra_info("sockname")[1]
    finally:
        transport.close()


def _silent_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


async def _look(main: int, spare: str, password: str = PASSWORD, attempts: int = 2) -> bool | None:
    return await hysteria_probe.spare_ports_open("127.0.0.1", main, spare, password, attempts=attempts, timeout=0.3)


async def test__spare_ports_open__all_answer__true() -> None:
    async with _listening() as main, _listening() as spare:
        assert await _look(main, f"{spare}-{spare}") is True


async def test__spare_ports_open__only_the_main_port_answers__false() -> None:
    async with _listening() as main:
        closed = _silent_port()
        assert await _look(main, f"{closed}-{closed}") is False


async def test__spare_ports_open__the_last_one_is_silent__false() -> None:
    async with _listening() as main, _listening() as first:
        assert await _look(main, f"{first}-{first + 2}") is False


async def test__spare_ports_open__nobody_answers__unknown() -> None:
    closed = _silent_port()
    assert await _look(closed, f"{closed}-{closed}") is None


async def test__spare_ports_open__another_server_there__unknown() -> None:
    async with _listening(password="another") as main:
        assert await _look(main, f"{main}-{main}") is None


async def test__spare_ports_open__lost_packets__asked_again() -> None:
    async with _listening(lose=2) as main:
        assert await _look(main, f"{main}-{main}", attempts=6) is True


async def test__spare_ports_open__no_such_name__unknown(monkeypatch: pytest.MonkeyPatch) -> None:
    def unknown(*_: object, **__: object) -> None:
        raise socket.gaierror

    monkeypatch.setattr(socket, "getaddrinfo", unknown)
    assert await hysteria_probe.spare_ports_open("vpn.example.com", 443, "20000-20999", PASSWORD) is None


def test__is_answer__noise__no() -> None:
    mine = b"12345678"
    for noise in (b"", b"short", b"\0" * 40, hysteria_probe.knock(PASSWORD, mine)):
        assert not hysteria_probe.is_answer(PASSWORD, mine, noise)
