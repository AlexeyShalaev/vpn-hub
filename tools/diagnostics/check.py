"""Explicit VPN Hub client-side transfer check. Python 3.11+, standard library only."""

from __future__ import annotations

import argparse
import getpass
import hashlib
import http.client
import ipaddress
import json
import queue
import re
import socket
import ssl
import sys
import threading
import time
import uuid
import warnings
from collections.abc import Callable, Iterator
from contextlib import contextmanager
from dataclasses import dataclass
from functools import partial
from pathlib import Path
from typing import Any, Never, TypeVar

T = TypeVar("T")
SIZES = (4096, 65536, 1048576)
PROTOCOLS = ("awg", "awg_legacy", "xray", "xray_xhttp", "openvpn", "outline", "hysteria2")
_FAMILIES = {"ipv4": socket.AF_INET, "ipv6": socket.AF_INET6}
_HOST = re.compile(
    r"https://((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{0,58}[a-z0-9]))(?::443)?/?",
    re.IGNORECASE | re.ASCII,
)


class DiagnosticError(Exception):
    """Fixed local reason code. Never propagate response text or credentials."""


class UnreachedError(DiagnosticError):
    """The Hub never answered a permission request. Nothing further is attempted."""

    def __init__(self, stage: str, dns: dict[str, Any] | None) -> None:
        super().__init__("dns_error" if stage == "dns" else "permission_unavailable")
        self.stage = stage
        self.dns = dns


class _Parser(argparse.ArgumentParser):
    def error(self, message: str) -> Never:
        raise DiagnosticError("invalid_arguments")


@dataclass(frozen=True)
class Target:
    host: str
    address: str
    family: str
    dns: dict[str, Any] | None = None  # how the lookup went: result and duration, no names or addresses


def _bounded(seconds: int, operation: Callable[[], T]) -> T:  # noqa: UP047 - Python 3.11 CLI
    # Socket timeouts alone do not bound DNS or a peer that trickles headers.
    # The worker does a single lookup or request. Only the caller can start the next one.
    result: queue.Queue[T | Exception] = queue.Queue(maxsize=1)

    def invoke() -> None:
        try:
            result.put(operation())
        except Exception as exc:
            result.put(exc)

    threading.Thread(target=invoke, daemon=True).start()
    try:
        value = result.get(timeout=seconds)
    except queue.Empty:
        raise TimeoutError from None
    if isinstance(value, Exception):
        raise value
    return value


def _allowed_address(raw: str) -> bool:
    address = ipaddress.ip_address(raw)
    if not address.is_global or address.is_multicast or address.is_reserved:
        return False
    if isinstance(address, ipaddress.IPv6Address):
        # Exclude scoped, translated, tunnel and local IPv6 addresses.
        return (
            address.scope_id is None
            and address in ipaddress.ip_network("2000::/3")
            and address.sixtofour is None
            and address.teredo is None
        )
    return raw != "168.63.129.16"  # Azure platform virtual address


def resolve(hub: str, family: str) -> Target:
    """Resolve the configured HTTPS origin once. Reject mixed public/private answers."""
    match = _HOST.fullmatch(hub) if len(hub) <= 266 else None
    if not match or len(match[1]) > 253:
        raise DiagnosticError("invalid_origin")
    host = match[1].lower()
    start = time.monotonic()

    def lookup(result: str) -> dict[str, Any]:
        return {"result": result, "ms": int(1000 * (time.monotonic() - start))}

    try:
        records = _bounded(
            4, lambda: socket.getaddrinfo(host + ".", 443, family=_FAMILIES[family], type=socket.SOCK_STREAM)
        )
    except TimeoutError:
        raise UnreachedError("dns", lookup("timeout")) from None
    except OSError:
        raise UnreachedError("dns", lookup("failed")) from None
    dns = lookup("ok")
    if not records or any(not _allowed_address(str(record[4][0])) for record in records):
        raise DiagnosticError("unsafe_address")
    return Target(host, str(records[0][4][0]), family, dns)


class _Connection(http.client.HTTPSConnection):
    def __init__(self, target: Target) -> None:
        self.target = target
        # Construct a verifying client context without enabling SSLKEYLOGFILE.
        self.context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        self.context.load_default_certs()
        super().__init__(target.host, 443, timeout=5, context=self.context)

    def connect(self) -> None:
        # Connect only to the validated numeric address, retain Host and TLS name verification.
        with socket.socket(_FAMILIES[self.target.family], socket.SOCK_STREAM) as raw:
            raw.settimeout(5)
            raw.connect((self.target.address, 443))
            self.sock = self.context.wrap_socket(raw, server_hostname=self.target.host)


@contextmanager
def _get(target: Target, path: str, token: str) -> Iterator[http.client.HTTPResponse]:
    conn = _Connection(target)
    try:
        conn.request(
            "GET",
            path,
            headers={
                "X-Diagnostic-Token": token,
                "Accept-Encoding": "identity",
                "Cache-Control": "no-store, no-cache",
                "Connection": "close",
            },
        )
        with conn.getresponse() as response:
            yield response
    finally:
        conn.close()


def _direct(response: http.client.HTTPResponse, mime: str) -> bool:
    headers = response.headers
    controls = {item.strip().lower() for item in headers.get("Cache-Control", "").split(",")}
    return (
        len(headers.get_all("Content-Type", [])) == 1
        and headers.get_content_type() == mime
        and len(headers.get_all("Content-Encoding", [])) <= 1
        and headers.get("Content-Encoding", "identity").lower() == "identity"
        and "no-store" in controls
        and "Transfer-Encoding" not in headers
        and "Content-Range" not in headers
        and len(headers.get_all("Content-Length", [])) == 1
    )


def _permission(target: Target, base: str, token: str) -> bool:
    with _get(target, f"{base}/permission?nonce={uuid.uuid4()}", token) as response:
        if response.status != 200 or not _direct(response, "application/json"):
            return False
        length = int(response.headers["Content-Length"])
        if not 0 < length <= 1024:
            return False
        data = response.read(length)
        if len(data) != length:
            return False
        permission = json.loads(data)
        return isinstance(permission, dict) and permission.get("allowed") is True


def _sample(family: str, size: int, reason: str = "timeout") -> dict[str, Any]:
    return {
        "expectedBytes": size,
        "receivedBytes": 0,
        "status": None,
        "ttfbMs": None,
        "family": family,
        "route": "unknown",
        "integrity": False,
        "reason": reason,
    }


def _stage(error: Exception) -> str:
    if isinstance(error, TimeoutError):
        return "timeout"
    return "tls" if isinstance(error, ssl.SSLError) else "connection"


def report(
    args: argparse.Namespace, measurements: list[dict[str, Any]], permission: str, dns: dict[str, Any] | None
) -> dict[str, Any]:
    return {
        "version": 1,
        "runId": str(uuid.uuid4()),
        "serverId": args.server,
        "at": int(time.time()),
        "network": args.network,
        "mode": args.mode,
        "protocol": args.protocol,
        "permission": permission,
        **({"dns": dns} if dns else {}),
        "measurements": measurements,
    }


def _download(target: Target, base: str, token: str, size: int, sample: dict[str, Any]) -> dict[str, Any]:
    nonce = str(uuid.uuid4())
    expected = hashlib.shake_256(nonce.encode("ascii")).digest(size)
    start = time.monotonic()
    try:
        with _get(target, f"{base}/payload/{size}?nonce={nonce}", token) as response:
            if response.status in (401, 403, 404, 409, 423, 429):
                raise DiagnosticError("permission_denied")
            sample["status"] = response.status if 100 <= response.status <= 599 else None
            if response.status != 200:
                sample["reason"] = "http" if sample["status"] else "invalid_response"
                return sample
            headers = response.headers
            if (
                not _direct(response, "application/octet-stream")
                or headers["Content-Length"] != str(size)
                or headers.get_all("X-Diagnostic-Nonce") != [nonce]
            ):
                sample["reason"] = "invalid_response"
                return sample
            routes = headers.get_all("X-Diagnostic-Route", [])
            if len(routes) == 1 and routes[0] in ("matched", "mismatch"):
                sample["route"] = routes[0]
            offset = 0
            valid = True
            while offset < size:
                chunk = response.read1(min(16384, size - offset))
                if not chunk:
                    sample["reason"] = "interrupted"
                    return sample
                valid &= chunk == expected[offset : offset + len(chunk)]
                if offset == 0:
                    sample["ttfbMs"] = int(1000 * (time.monotonic() - start))
                offset += len(chunk)
                sample["receivedBytes"] = offset
            sample.update(integrity=valid, reason="ok" if valid else "corrupt")
    except TimeoutError:
        sample["reason"] = "timeout"
    except ssl.SSLError:
        sample["reason"] = "tls"
    except (OSError, http.client.HTTPException):
        sample["reason"] = "interrupted" if sample["status"] else "connection"
    return sample


def run(args: argparse.Namespace, target: Target, token: str) -> dict[str, Any]:
    """Collect a single, explicitly requested run. Never import or change routes."""
    if not re.fullmatch(r"[a-zA-Z0-9_-]{43}", token):
        raise DiagnosticError("invalid_token")
    base = f"/api/v1/servers/{args.server}/diagnostics"
    measurements: list[dict[str, Any]] = []
    for size in SIZES:
        try:
            allowed = _bounded(6, lambda: _permission(target, base, token))
        except (OSError, http.client.HTTPException) as exc:
            if not measurements:
                raise UnreachedError(_stage(exc), target.dns) from None
            # Permission was confirmed earlier in this run: record the stage, send nothing more.
            measurements.append(_sample(target.family, size, _stage(exc)))
            break
        except ValueError:
            raise DiagnosticError("permission_unavailable") from None
        if not allowed:
            raise DiagnosticError("permission_denied")
        progress = _sample(target.family, size)
        try:
            sample = _bounded(12, partial(_download, target, base, token, size, progress))
        except TimeoutError:
            # Freeze partial progress if a slow stream reaches the overall deadline.
            sample = {**progress, "reason": "timeout", "integrity": False}
        measurements.append(sample)
        if sample["reason"] != "ok":
            break
    return report(args, measurements, "confirmed", target.dns)


def _arguments(argv: list[str] | None) -> argparse.Namespace:
    parser = _Parser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--hub", required=True, help="Your own HTTPS Hub origin on port 443")
    parser.add_argument("--server", required=True, help="Internal server ID")
    parser.add_argument("--network", required=True, choices=["home", "mobile"])
    parser.add_argument("--mode", required=True, choices=["baseline", "tunnel"])
    parser.add_argument("--protocol", required=True, choices=PROTOCOLS, help="Protocol ID under comparison")
    parser.add_argument("--family", choices=list(_FAMILIES), default="ipv4")
    parser.add_argument("--output", required=True, help="New .json filename in the current directory")
    args = parser.parse_args(argv)
    if (
        not re.fullmatch(r"[a-zA-Z0-9_-]{1,32}", args.server)
        or not re.fullmatch(r"[a-zA-Z0-9_-]{1,64}\.json", args.output)
        or re.fullmatch(r"(?:CON|PRN|AUX|NUL|COM\d|LPT\d)\.json", args.output, re.IGNORECASE)
    ):
        raise DiagnosticError("invalid_arguments")
    if Path(args.output).exists():
        raise DiagnosticError("output_exists")
    return args


def _save(destination: Path, data: dict[str, Any]) -> None:
    with destination.open("x", encoding="utf-8") as file:
        json.dump(data, file, indent=2)
        file.write("\n")


def main(argv: list[str] | None = None) -> int:
    """Write a new local report only. Never accept credentials on the command line."""
    try:
        args = _arguments(argv)
        destination = Path(args.output)
        try:
            target = resolve(args.hub, args.family)
            with warnings.catch_warnings():
                warnings.simplefilter("error", getpass.GetPassWarning)
                token = getpass.getpass(f"One-time diagnostic token for https://{target.host}: ")
            data = run(args, target, token)
        except UnreachedError as exc:
            measurements = [_sample(args.family, SIZES[0], exc.stage)]
            _save(destination, report(args, measurements, "unconfirmed", exc.dns))
            sys.stdout.write("Hub not reached before permission. View-only report saved; Hub will not import it.\n")
            raise
        _save(destination, data)
        sys.stdout.write("Local report saved. Review before importing into Hub. No report was uploaded.\n")
    except DiagnosticError as exc:
        sys.stderr.write(f"{exc}\n")
    except (EOFError, getpass.GetPassWarning, KeyboardInterrupt):
        sys.stderr.write("interactive_terminal_required\n")
    except Exception:
        sys.stderr.write("diagnostic_error\n")
    else:
        return 0
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
