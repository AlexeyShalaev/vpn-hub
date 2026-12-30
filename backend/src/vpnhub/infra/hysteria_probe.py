"""Does a Hysteria2 server answer on its spare UDP ports, seen from the hub and not from the server itself.

The firewall of a hosting provider is invisible from inside the server, and a program that was given closed ports
would lose the connection on every change of the port. So the hub knocks before it gives them out.

The knock needs no account: QUIC answers a packet of an unknown version with the list of versions that it knows
(RFC 9000, section 6.1). Hysteria hides its packets with Salamander, so only the password of the obfuscation is needed.
"""

from __future__ import annotations

import asyncio
import hashlib
import os
import socket

_SALT = 8
_SIZE = 1200  # a server may ignore an unknown version in a smaller packet
_UNKNOWN_VERSION = bytes.fromhex("1a2a3a4a")  # reserved by RFC 9000 for exactly this
_ATTEMPTS = 5
_TIMEOUT = 1.0


def _salamander(password: bytes, salt: bytes, data: bytes) -> bytes:
    key = hashlib.blake2b(password + salt, digest_size=32).digest()
    return bytes(b ^ key[i % 32] for i, b in enumerate(data))


def knock(password: str, mine: bytes) -> bytes:
    """A packet that a Hysteria2 server with this password answers; `mine` is the id to be repeated in the answer."""
    head = b"\xc0" + _UNKNOWN_VERSION + b"\x08" + os.urandom(8) + bytes([len(mine)]) + mine
    salt = os.urandom(_SALT)
    return salt + _salamander(password.encode(), salt, head.ljust(_SIZE, b"\0"))


def is_answer(password: str, mine: bytes, packet: bytes) -> bool:
    plain = _salamander(password.encode(), packet[:_SALT], packet[_SALT:])
    return len(plain) > 6 and plain[0] >= 0x80 and plain[1:6] == bytes([0, 0, 0, 0, len(mine)]) and mine in plain[6:]


class _Knock(asyncio.DatagramProtocol):
    def __init__(self, password: str, mine: bytes) -> None:
        self.password, self.mine = password, mine
        self.answered = asyncio.Event()

    def datagram_received(self, data: bytes, addr: object) -> None:
        if is_answer(self.password, self.mine, data):
            self.answered.set()


async def _answers(address: str, port: int, password: str, attempts: int, timeout: float) -> bool:
    mine = os.urandom(8)
    try:
        transport, protocol = await asyncio.get_running_loop().create_datagram_endpoint(
            lambda: _Knock(password, mine), remote_addr=(address, port)
        )
    except OSError:
        return False
    try:
        for _ in range(attempts):
            transport.sendto(knock(password, mine))
            try:
                async with asyncio.timeout(timeout):
                    await protocol.answered.wait()
            except TimeoutError:
                continue
            return True
        return False
    finally:
        transport.close()


async def spare_ports_open(
    host: str, port: int, spare: str, password: str, *, attempts: int = _ATTEMPTS, timeout: float = _TIMEOUT
) -> bool | None:
    """True: the first, the middle and the last of the spare ports answer. False: the main port does, they do not.

    None: not even the main port answers, so nothing is known (the server is down, or the hub has no way out by UDP).
    `spare` is "20000-20999". A name with several addresses must answer on each of them: a program may take any.
    """
    first, last = (int(p) for p in spare.split("-"))
    ports = (port, first, (first + last) // 2, last)
    try:
        found = await asyncio.get_running_loop().getaddrinfo(host, port, type=socket.SOCK_DGRAM)
    except OSError:
        return None
    addresses = sorted({str(info[4][0]) for info in found})
    results = await asyncio.gather(*(_answers(a, p, password, attempts, timeout) for a in addresses for p in ports))
    if not all(results[:: len(ports)]):
        return None
    return all(results)
