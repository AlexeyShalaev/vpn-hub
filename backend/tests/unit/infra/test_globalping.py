"""Real answers of Globalping, taken on 30.12.2026 from public test hosts; names and addresses are replaced."""

from __future__ import annotations

import io
import json
import urllib.request
from email.message import Message
from pathlib import Path
from typing import Any
from urllib.error import HTTPError, URLError

import pytest

from vpnhub.infra import globalping
from vpnhub.infra.globalping import PLACES, LimitError, Word, again, measure, public_address

pytestmark = pytest.mark.unit

_ANSWERS = Path(__file__).parent / "globalping"


class _Service:
    """Globalping without a network: every request is answered by the next thing in the list."""

    def __init__(self, monkeypatch: pytest.MonkeyPatch, *answers: Any) -> None:
        self.answers = list(answers)
        self.asked: list[urllib.request.Request] = []
        monkeypatch.setattr(urllib.request.OpenerDirector, "open", self._open)
        monkeypatch.setattr(globalping, "_POLL", 0)

    def _open(self, request: urllib.request.Request, timeout: float) -> Any:
        assert timeout
        self.asked.append(request)
        answer = self.answers.pop(0) if len(self.answers) > 1 else self.answers[0]
        if isinstance(answer, Exception):
            raise answer
        if isinstance(answer, str):
            answer = (_ANSWERS / f"{answer}.json").read_bytes()
        return io.BytesIO(answer if isinstance(answer, bytes) else json.dumps(answer).encode())


def refusal(code: int, **headers: str) -> HTTPError:
    message = Message()
    for name, value in headers.items():
        message[name.replace("_", "-")] = value
    return HTTPError("https://api.example", code, "no", message, io.BytesIO(b"{}"))


@pytest.mark.parametrize(
    ("answer", "ok", "refused"),
    [("answers", True, False), ("silent", False, False), ("refused", False, True), ("no_name", None, False)],
)
async def test_what_an_answer_means(
    monkeypatch: pytest.MonkeyPatch, answer: str, ok: bool | None, refused: bool
) -> None:
    _Service(monkeypatch, {"id": "x"}, answer)
    words = await measure("203.0.113.10", 443, PLACES)
    assert [(w.country, w.home) for w in words] == [("RU", True), ("DE", False)]
    assert [(w.ok, w.refused) for w in words] == [(ok, refused)] * 2
    assert [w.ms for w in words] == ([186, 101] if ok else [None, None])


async def test_only_the_address_and_the_port_are_sent(monkeypatch: pytest.MonkeyPatch) -> None:
    service = _Service(monkeypatch, {"id": "x"}, "running", "answers")
    await measure("203.0.113.10", 8443, PLACES)
    sent, *looks = service.asked
    assert sent.full_url == "https://api.globalping.io/v1/measurements"
    assert json.loads(sent.data) == {  # type: ignore[arg-type]
        "type": "ping",
        "target": "203.0.113.10",
        "measurementOptions": {"protocol": "TCP", "port": 8443, "packets": 3},
        "locations": [
            {"country": "RU", "tags": ["eyeball-network"], "limit": 6},
            {"country": "RU", "tags": ["datacenter-network"], "limit": 3},
            {"country": "DE", "limit": 1},
            {"country": "NL", "limit": 1},
        ],
    }
    assert "vpn" not in str(sent.header_items()).lower()
    assert [look.full_url.rsplit("/", 1)[1] for look in looks] == ["x", "x"], "it is asked until it is ready"


async def test_probes_that_are_too_slow_have_not_said_anything(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(globalping, "_DEADLINE", 0.05)
    _Service(monkeypatch, {"id": "x"}, "running")
    assert [w.ok for w in await measure("203.0.113.10", 443, PLACES)] == [None, None]


async def test_one_lost_look_at_the_results_is_not_the_end(monkeypatch: pytest.MonkeyPatch) -> None:
    _Service(monkeypatch, {"id": "x"}, TimeoutError(), "answers")
    assert all(w.ok for w in await measure("203.0.113.10", 443, PLACES))
    monkeypatch.setattr(globalping, "_DEADLINE", 0.05)
    _Service(monkeypatch, {"id": "x"}, URLError("no route"))
    with pytest.raises(TimeoutError):
        await measure("203.0.113.10", 443, PLACES)


@pytest.mark.parametrize(
    ("headers", "wait"),
    [
        ({"X_RateLimit_Reset": "2303"}, 2303),
        ({"Retry_After": "4", "X_RateLimit_Reset": "2303"}, 4),
        ({"X_RateLimit_Reset": "999999"}, 3600),
        ({"X_RateLimit_Reset": "soon"}, 3600),
        ({}, 3600),
    ],
)
async def test_no_tests_are_left(monkeypatch: pytest.MonkeyPatch, headers: dict[str, str], wait: int) -> None:
    _Service(monkeypatch, refusal(429, **headers))
    with pytest.raises(LimitError) as caught:
        await measure("203.0.113.10", 443, PLACES)
    assert caught.value.wait == wait


@pytest.mark.parametrize(
    "answer", [refusal(422), refusal(500), URLError("no route"), TimeoutError(), b"<html>", {"no": "id"}, b"[]"]
)
async def test_every_other_failure_is_one_of_the_known(monkeypatch: pytest.MonkeyPatch, answer: Any) -> None:
    _Service(monkeypatch, answer)
    with pytest.raises(globalping.ERRORS) as caught:
        await measure("203.0.113.10", 443, PLACES)
    assert not isinstance(caught.value, LimitError)


async def test_an_endless_answer_is_not_read(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(globalping, "_SIZE", 100)
    _Service(monkeypatch, b" " * 200)
    with pytest.raises(ValueError, match="too long"):
        await measure("203.0.113.10", 443, PLACES)


def test_the_silent_networks_are_asked_again_by_name() -> None:
    home = Word("RU", "Moscow", 64500, "Home One", True, False)
    abroad = Word("DE", "Berlin", 64501, "Host", False, False)
    assert again([home, abroad, home]) == [
        {"country": "RU", "city": "Moscow", "asn": 64500, "tags": ["eyeball-network"], "limit": 2},
        {"country": "DE", "city": "Berlin", "asn": 64501, "tags": ["datacenter-network"], "limit": 1},
    ]


@pytest.mark.parametrize(
    "host",
    ["10.0.0.1", "127.0.0.1", "192.168.1.5", "169.254.1.1", "100.64.0.1", "0.0.0.0", "224.0.0.1", "203.0.113.1", "::1",
     "fe80::1", "fd00::1", "::ffff:10.0.0.1"],
)  # fmt: skip
async def test_private_addresses_do_not_leave_the_hub(host: str) -> None:
    assert await public_address(host) is None


async def test_a_name_stays_at_home_and_its_address_is_sent(monkeypatch: pytest.MonkeyPatch) -> None:
    found: Any = ["10.0.0.1", "2606:4700:4700::1111", "1.1.1.1"]

    class _Loop:
        async def getaddrinfo(self, host: str, *_: Any, **__: Any) -> list[Any]:
            if not found:
                raise OSError("no such name")
            return [(0, 0, 0, "", (ip, 0)) for ip in found]

    monkeypatch.setattr(globalping.asyncio, "get_running_loop", _Loop)
    assert await public_address("hub.example.com") == "1.1.1.1"
    found.clear()
    assert await public_address("hub.example.com") is None
    assert await public_address("8.8.8.8") == "8.8.8.8"
