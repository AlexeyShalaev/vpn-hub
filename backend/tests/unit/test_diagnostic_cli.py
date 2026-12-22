"""Synthetic Hub transport for the one-shot diagnostic client. No DNS or sockets."""

from __future__ import annotations

import hashlib
import io
import json
import ssl
import time
import uuid
from collections.abc import Callable
from contextlib import nullcontext
from http.client import HTTPMessage
from pathlib import Path
from types import ModuleType, SimpleNamespace
from unittest.mock import Mock
from urllib.parse import parse_qs, urlsplit

import pytest

from vpnhub.infra.provisioning.constants import PROTOCOLS
from vpnhub.services.diagnostics import ClientReport

pytestmark = pytest.mark.unit
TOKEN = "Z" * 43
BASE = "/api/v1/servers/synthetic/diagnostics"
ARGS = [
    "--hub",
    "https://hub.example.org",
    "--server",
    "synthetic",
    "--network",
    "home",
    "--mode",
    "tunnel",
    "--protocol",
    "awg",
    "--output",
    "home.json",
]


@pytest.fixture
def cli(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> ModuleType:
    monkeypatch.syspath_prepend(str(Path(__file__).resolve().parents[3]))
    from tools.diagnostics import check

    def offline(*args, **kwargs):
        pytest.fail("unexpected network activity")

    monkeypatch.chdir(tmp_path)
    monkeypatch.setattr(check.socket, "getaddrinfo", offline)
    monkeypatch.setattr(check.socket, "socket", offline)
    return check


class Hub:
    def __init__(self) -> None:
        self.calls: list[str] = []
        self.change: Callable = lambda path, response: None
        self.closed = 0

    def request(self, method: str, path: str, headers: dict) -> None:
        assert method == "GET"
        assert headers["X-Diagnostic-Token"] == TOKEN
        assert "Cookie" not in headers and TOKEN not in path
        assert headers["Accept-Encoding"] == "identity"
        url = urlsplit(path)
        assert url.path.startswith(BASE + "/") and not url.netloc
        self.nonce = parse_qs(url.query)["nonce"][0]
        assert uuid.UUID(self.nonce).version == 4
        self.calls.append(url.path.removeprefix(BASE + "/"))

    def getresponse(self):
        path = self.calls[-1]
        headers = HTTPMessage()
        headers["Cache-Control"] = "no-store"
        if path == "permission":
            headers["Content-Type"] = "application/json"
            body = b'{"allowed":true}'
        else:
            headers["Content-Type"] = "application/octet-stream"
            headers["X-Diagnostic-Nonce"] = self.nonce
            body = hashlib.shake_256(self.nonce.encode("ascii")).digest(int(path.split("/")[1]))
        headers["Content-Length"] = str(len(body))
        response = io.BytesIO(body)
        response.headers = headers
        response.status = 200
        self.change(path, response)
        return response

    def close(self) -> None:
        self.closed += 1


@pytest.fixture
def hub(cli: ModuleType, monkeypatch: pytest.MonkeyPatch) -> Hub:
    hub = Hub()
    monkeypatch.setattr(cli, "_Connection", lambda target: hub)
    monkeypatch.setattr(cli.getpass, "getpass", lambda prompt: TOKEN)
    monkeypatch.setattr(cli, "resolve", lambda hub, family: cli.Target("hub.example.org", "192.0.2.1", family))
    return hub


def test_two_networks_and_partial_transfer(cli, hub, capsys) -> None:
    def change(path, response):
        if path == "payload/65536":
            response.truncate(16384)

    hub.change = change
    assert cli.main(ARGS) == 0
    assert hub.calls == ["permission", "payload/4096", "permission", "payload/65536"]
    assert hub.closed == 4
    home = json.loads(Path("home.json").read_text())
    assert ClientReport.model_validate(home).permission == "confirmed"
    assert home["network"] == "home" and home["mode"] == "tunnel"
    assert home["serverId"] == "synthetic" and home["version"] == 1
    assert uuid.UUID(home["runId"]).version == 4
    first, last = home["measurements"]
    assert first["integrity"] and first["route"] == "unknown"
    assert last == {
        "expectedBytes": 65536,
        "receivedBytes": 16384,
        "status": 200,
        "family": "ipv4",
        "integrity": False,
        "reason": "interrupted",
        "route": "unknown",
        "ttfbMs": last["ttfbMs"],
    }
    assert isinstance(last["ttfbMs"], int) and last["ttfbMs"] >= 0
    hub.change = lambda path, response: response.headers.add_header("X-Diagnostic-Route", "mismatch")
    mobile_args = [{"home": "mobile", "home.json": "mobile.json"}.get(arg, arg) for arg in ARGS]
    assert cli.main([*mobile_args, "--family", "ipv6"]) == 0
    mobile = json.loads(Path("mobile.json").read_text())
    assert mobile["network"] == "mobile" and mobile["runId"] != home["runId"]
    assert [m["receivedBytes"] for m in mobile["measurements"]] == list(cli.SIZES)
    assert all(m["family"] == "ipv6" and m["route"] == "mismatch" and m["integrity"] for m in mobile["measurements"])
    out, err = capsys.readouterr()
    data = json.dumps([mobile, home, out, err])
    assert all(secret not in data for secret in (TOKEN, hub.nonce, "192.0.2.1", "hub.example.org"))
    assert cli.main(ARGS) == 2
    assert json.loads(Path("home.json").read_text()) == home


@pytest.mark.parametrize(
    ("fault", "reason"),
    [
        ("bad-content", "corrupt"),
        ("redirect", "http"),
        ("portal", "invalid_response"),
        ("compressed", "invalid_response"),
        ("cache", "invalid_response"),
        ("oversize", "invalid_response"),
        ("truncated", "interrupted"),
    ],
)
def test_untrusted_or_incomplete_response(cli, hub, fault, reason) -> None:
    def change(path, response):
        if path == "permission":
            return
        if fault == "bad-content":
            response.write(b"\xff" * 4096)
            response.seek(0)
        if fault == "redirect":
            response.status = 302
            response.headers["Location"] = "http://127.0.0.1/"
        if fault == "portal":
            response.headers.replace_header("Content-Type", "text/html")
        if fault == "compressed":
            response.headers["Content-Encoding"] = "gzip"
        if fault == "cache":
            response.headers.replace_header("X-Diagnostic-Nonce", str(uuid.uuid4()))
        if fault == "oversize":
            response.headers.replace_header("Content-Length", "1048577")
        if fault == "truncated":
            response.truncate(0)

    hub.change = change
    assert cli.main(ARGS) == 0
    assert hub.calls == ["permission", "payload/4096"]
    (sample,) = json.loads(Path("home.json").read_text())["measurements"]
    assert not sample["integrity"] and sample["reason"] == reason
    assert sample["receivedBytes"] == (4096 if fault == "bad-content" else 0)


@pytest.mark.parametrize("at", [1, 2, 3])
def test_revoked_permission_ends_run_without_next_request(cli, hub, at, capsys) -> None:
    def revoke(path, response):
        if len(hub.calls) == at:
            response.status = 409

    hub.change = revoke
    assert cli.main(ARGS) == 2
    assert capsys.readouterr().err == "permission_denied\n"
    assert len(hub.calls) == at
    assert not Path("home.json").exists()


@pytest.mark.parametrize("address", ["127.0.0.1", "169.254.169.254", "168.63.129.16", "10.1.1.1", "::1", "fd00::1"])
def test_reject_unsafe_resolution_including_mixed_rrsets(cli, monkeypatch, address) -> None:
    records = [(None, None, None, None, (ip, 443)) for ip in ("8.8.8.8", address)]
    monkeypatch.setattr(cli.socket, "getaddrinfo", lambda *args, **kwargs: records)
    with pytest.raises(cli.DiagnosticError, match="unsafe_address"):
        cli.resolve(ARGS[1], "ipv4")


def test_dns_timeout_stops_before_permission(cli, monkeypatch, capsys) -> None:
    def stalled(*args, **kwargs):
        raise TimeoutError("sensitive exception text")

    monkeypatch.setattr(cli.socket, "getaddrinfo", stalled)
    monkeypatch.setattr(cli, "_Connection", lambda target: pytest.fail("request after DNS failure"))
    monkeypatch.setattr(cli.getpass, "getpass", lambda prompt: pytest.fail("token is not needed"))
    assert cli.main(ARGS) == 2
    out, err = capsys.readouterr()
    assert err == "dns_error\n" and "View-only" in out
    report = json.loads(Path("home.json").read_text())
    assert report["permission"] == "unconfirmed"
    assert report["measurements"] == [
        {
            "expectedBytes": 4096,
            "receivedBytes": 0,
            "status": None,
            "ttfbMs": None,
            "family": "ipv4",
            "route": "unknown",
            "integrity": False,
            "reason": "dns",
        }
    ]
    assert ClientReport.model_validate(report).permission == "unconfirmed"
    assert report["dns"]["result"] == "timeout" and report["dns"]["ms"] >= 0
    assert "sensitive" not in json.dumps(report)


def test_unknown_name_is_told_apart_from_a_timeout(cli, monkeypatch) -> None:
    def missing(*args, **kwargs):
        raise cli.socket.gaierror(8, "sensitive.example")

    monkeypatch.setattr(cli.socket, "getaddrinfo", missing)
    assert cli.main(ARGS) == 2
    text = Path("home.json").read_text()
    assert ClientReport.model_validate_json(text).dns.result == "failed"
    assert "sensitive" not in text


@pytest.mark.parametrize("reached", [True, False])
def test_lookup_time_reaches_the_report(cli, monkeypatch, reached) -> None:
    """The measured lookup is saved whether or not the Hub answered later; no name or address leaks."""

    def slow(*args, **kwargs):
        time.sleep(0.05)
        return [(None, None, None, None, ("8.8.8.8", 443))]

    def refused(path, response):
        raise ConnectionRefusedError

    hub = Hub()  # not the fixture: it replaces resolve(), which is under test
    monkeypatch.setattr(cli, "_Connection", lambda target: hub)
    monkeypatch.setattr(cli.getpass, "getpass", lambda prompt: TOKEN)
    monkeypatch.setattr(cli.socket, "getaddrinfo", slow)
    if not reached:
        hub.change = refused
    args = cli._arguments(ARGS)
    assert cli.resolve(args.hub, args.family).dns["ms"] >= 50
    assert cli.main(ARGS) == (0 if reached else 2)
    text = Path("home.json").read_text()
    report = ClientReport.model_validate_json(text)
    assert report.dns.result == "ok" and 50 <= report.dns.ms < 4000
    assert "8.8.8.8" not in text and "hub.example.org" not in text


@pytest.mark.parametrize(
    "origin",
    [
        "http://hub.example.org",
        "https://user@hub.example.org",
        "https://x.org/path",
        "https://x.org:444",
        "https://127.0.0.1",
        "https://hub.xn--",
        "https://hub.xn--p1ai-",
    ],
)
def test_invalid_origins_fail_before_dns(cli, origin) -> None:
    with pytest.raises(cli.DiagnosticError, match="invalid_origin"):
        cli.resolve(origin, "ipv4")


def test_idn_punycode_origin(cli, monkeypatch) -> None:
    resolver = Mock(return_value=[(None, None, None, None, ("8.8.8.8", 443))])
    monkeypatch.setattr(cli.socket, "getaddrinfo", resolver)
    assert cli.resolve("https://hub.xn--p1ai", "ipv4").host == "hub.xn--p1ai"
    assert resolver.call_args.args[0] == "hub.xn--p1ai."


def test_deadline_preserves_received_bytes(cli, hub, monkeypatch) -> None:
    def bounded(seconds: int, operation: Callable):
        if seconds == 6:
            return operation()
        progress = operation.args[-1]
        progress.update(status=200, ttfbMs=1, receivedBytes=1024)
        raise TimeoutError

    monkeypatch.setattr(cli, "_bounded", bounded)
    report = cli.run(cli._arguments(ARGS), SimpleNamespace(family="ipv4", dns=None), TOKEN)
    (sample,) = report["measurements"]
    assert sample["receivedBytes"] == 1024 and sample["reason"] == "timeout"
    assert sample["integrity"] is False


def test_connection_uses_validated_address_and_verifies_original_name(cli, monkeypatch) -> None:
    resolver = Mock(return_value=[(None, None, None, None, ("8.8.8.8", 443))])
    monkeypatch.setattr(cli.socket, "getaddrinfo", resolver)
    target = cli.resolve(ARGS[1], "ipv4")
    raw = Mock()
    monkeypatch.setattr(cli.socket, "socket", lambda *args: nullcontext(raw))
    conn = cli._Connection(target)
    assert conn.context.check_hostname and conn.context.verify_mode == cli.ssl.CERT_REQUIRED
    wrap = Mock()
    monkeypatch.setattr(conn.context, "wrap_socket", wrap)
    conn.connect()
    raw.connect.assert_called_once_with(("8.8.8.8", 443))
    wrap.assert_called_once_with(raw, server_hostname="hub.example.org")
    resolver.assert_called_once()
    conn.close()


def test_cli_protocol_choices_match_hub(cli) -> None:
    assert set(cli.PROTOCOLS) == set(PROTOCOLS)


@pytest.mark.parametrize(
    ("error", "reason"),
    [(TimeoutError, "timeout"), (ssl.SSLError, "tls"), (ConnectionRefusedError, "connection")],
)
def test_missing_permission_no_fallback_to_old_file(cli, hub, capsys, error, reason) -> None:
    Path("previous.json").write_text('{"allowed":true}')

    def failed(path, response):
        raise error("do not log this")

    hub.change = failed
    assert cli.main(ARGS) == 2
    assert capsys.readouterr().err == "permission_unavailable\n"
    assert hub.calls == ["permission"]
    report = ClientReport.model_validate_json(Path("home.json").read_text())
    assert report.permission == "unconfirmed"
    assert [(m.reason, m.received_bytes, m.status) for m in report.measurements] == [(reason, 0, None)]
    assert Path("previous.json").read_text() == '{"allowed":true}'


def test_malformed_permission_answer_writes_nothing(cli, hub, capsys) -> None:
    def malformed(path, response):
        response.write(b"{not json}")
        response.seek(0)

    hub.change = malformed
    assert cli.main(ARGS) == 2
    assert capsys.readouterr().err == "permission_unavailable\n"
    assert hub.calls == ["permission"]
    assert not Path("home.json").exists()


@pytest.mark.parametrize(
    ("error", "reason"),
    [(TimeoutError, "timeout"), (ssl.SSLError, "tls"), (ConnectionResetError, "connection")],
)
@pytest.mark.parametrize("step", ["permission", "payload/65536"])
def test_failure_before_first_byte_after_permission(cli, hub, error, reason, step) -> None:
    def fail(path, response):
        if len(hub.calls) > 2 and path == step:
            raise error("do not log this")

    hub.change = fail
    assert cli.main(ARGS) == 0
    assert hub.calls == ["permission", "payload/4096", "permission", "payload/65536"][: 3 + (step != "permission")]
    report = ClientReport.model_validate_json(Path("home.json").read_text())
    assert report.permission == "confirmed"
    first, last = report.measurements
    assert first.integrity
    assert (last.expected_bytes, last.received_bytes, last.status, last.ttfb_ms) == (65536, 0, None, None)
    assert (last.reason, last.integrity) == (reason, False)


@pytest.mark.parametrize(
    ("flag", "value"),
    [("--output", "../out.json"), ("--output", "NUL.json"), ("--server", "a/b"), ("--protocol", "unrecognized")],
)
def test_invalid_arguments_never_contact_hub(cli, hub, flag, value) -> None:
    argv = ARGS.copy()
    argv[argv.index(flag) + 1] = value
    assert cli.main(argv) == 2
    assert hub.calls == []
