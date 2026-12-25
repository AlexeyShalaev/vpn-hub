"""A small Telegram client: Fake TLS and obfuscated MTProto up to the answer of a data centre. No account."""

import asyncio
import hashlib
import hmac
import os
import struct
import time

from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes


def _ext(kind: int, body: bytes) -> bytes:
    return struct.pack(">HH", kind, len(body)) + body


def client_hello(secret: bytes, domain: str) -> bytes:
    name = domain.encode()
    sni = struct.pack(">HBH", len(name) + 3, 0, len(name)) + name
    extensions = b"".join(
        (
            _ext(0, sni),
            _ext(23, b""),
            _ext(65281, b"\0"),
            _ext(10, bytes.fromhex("0008001d00170018") + b"\x00\x19"),
            _ext(11, b"\x01\x00"),
            _ext(16, bytes.fromhex("000c02683208687474702f312e31")),
            _ext(13, bytes.fromhex("0010040308040401050308050501080606010201")[:18]),
            _ext(51, struct.pack(">HHH", 36, 29, 32) + os.urandom(32)),
            _ext(45, b"\x01\x01"),
            _ext(43, bytes.fromhex("0403040303")),
        )
    )
    ciphers = bytes.fromhex("130113021303c02bc02fc02cc030cca9cca8")
    head = b"\x03\x03" + bytes(32) + b"\x20" + os.urandom(32) + struct.pack(">H", len(ciphers)) + ciphers + b"\x01\x00"
    pad = 517 - 5 - 4 - len(head) - 2 - len(extensions) - 4
    extensions += _ext(21, bytes(pad))
    body = head + struct.pack(">H", len(extensions)) + extensions
    hello = b"\x16\x03\x01" + struct.pack(">H", len(body) + 4) + b"\x01" + len(body).to_bytes(3, "big") + body
    digest = hmac.new(secret, hello, hashlib.sha256).digest()
    stamp = struct.unpack("<I", digest[28:])[0] ^ int(time.time())
    return hello[:11] + digest[:28] + struct.pack("<I", stamp) + hello[43:]


class Refused(Exception):
    pass


class Telegram:
    """async with Telegram(host, port, secret_hex) as t: await t.ask()"""

    def __init__(self, host: str, port: int, secret: str, dc: int = 2) -> None:
        raw = bytes.fromhex(secret)
        assert raw[0] == 0xEE
        self.host, self.port, self.key, self.domain, self.dc = host, port, raw[1:17], raw[17:].decode(), dc
        self.buffer = b""

    async def __aenter__(self) -> "Telegram":
        self.reader, self.writer = await asyncio.wait_for(asyncio.open_connection(self.host, self.port), 5)
        try:
            await asyncio.wait_for(self._hello(), 10)
        except (TimeoutError, asyncio.IncompleteReadError, ConnectionError) as e:
            self.writer.close()
            raise Refused(type(e).__name__) from e
        except Refused:
            self.writer.close()
            raise
        return self

    async def __aexit__(self, *_: object) -> None:
        self.writer.close()

    async def _record(self) -> tuple[int, bytes, bytes]:
        head = await self.reader.readexactly(5)
        body = await self.reader.readexactly(int.from_bytes(head[3:], "big"))
        return head[0], body, head

    async def _hello(self) -> None:
        hello = client_hello(self.key, self.domain)
        self.writer.write(hello)
        answer = b""
        while True:
            kind, body, head = await self._record()
            answer += head + body
            if kind == 23:
                break
            if kind == 21:
                raise Refused("TLS alert")
        digest = answer[11:43]
        blank = answer[:11] + bytes(32) + answer[43:]
        if hmac.new(self.key, hello[11:43] + blank, hashlib.sha256).digest() != digest:
            raise Refused("this is not the proxy but another TLS server")
        while True:
            start = bytearray(os.urandom(64))
            if start[0] != 0xEF and start[4:8] != bytes(4):
                break
        start[56:60] = b"\xdd" * 4
        start[60:62] = struct.pack("<h", self.dc)
        back = bytes(start[8:56])[::-1]

        def stream(key: bytes, iv: bytes):
            return Cipher(algorithms.AES(hashlib.sha256(key + self.key).digest()), modes.CTR(iv)).encryptor()

        self.out, self.into = stream(bytes(start[8:40]), bytes(start[40:56])), stream(back[:32], back[32:])
        sealed = self.out.update(bytes(start))
        self.writer.write(b"\x14\x03\x03\x00\x01\x01" + self._wrap(bytes(start[:56]) + sealed[56:]))

    @staticmethod
    def _wrap(data: bytes) -> bytes:
        return b"\x17\x03\x03" + struct.pack(">H", len(data)) + data

    async def _read(self, n: int) -> bytes:
        while len(self.buffer) < n:
            kind, body, _ = await self._record()
            if kind == 23:
                self.buffer += self.into.update(body)
        out, self.buffer = self.buffer[:n], self.buffer[n:]
        return out

    async def ask(self, timeout: float = 15) -> str:
        """req_pq_multi: the first question of every MTProto connection. Returns what the data centre answered."""
        nonce = os.urandom(16)
        message = struct.pack("<qqi", 0, int(time.time() * 2**32) & ~3, 20) + struct.pack("<I", 0xBE7E8EF1) + nonce
        pad = os.urandom(os.urandom(1)[0] % 16)
        self.writer.write(self._wrap(self.out.update(struct.pack("<I", len(message + pad)) + message + pad)))
        try:
            async with asyncio.timeout(timeout):
                size = struct.unpack("<I", await self._read(4))[0]
                answer = await self._read(size & 0x7FFFFFFF)
        except (TimeoutError, asyncio.IncompleteReadError, ConnectionError) as e:
            raise Refused(type(e).__name__) from e
        if answer[20:24] != struct.pack("<I", 0x05162463) or answer[24:40] != nonce:
            raise Refused(f"unexpected answer {answer[:24].hex()}")
        return "resPQ"
