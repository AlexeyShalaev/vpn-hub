"""The check from other networks: which answers give which conclusion, and what it changes in the other words."""

from __future__ import annotations

from typing import Any

import pytest

from vpnhub.infra.db.orm import models as m
from vpnhub.infra.globalping import Word
from vpnhub.infra.probe import ProbeResult
from vpnhub.services.evidence import Sighting, blocked_on, conclude, outside, outside_target, record_probe
from vpnhub.services.outside import AUTO_PAUSE, AUTO_TRIES, is_due, merge, verdict

pytestmark = pytest.mark.unit

NOW = 1_800_000_000.0
HOUR = 3600.0


def words(marks: str, *, start: int = 0) -> list[Word]:
    """ "+" answers, "-" silent, "x" refused, "?" the probe failed. The part after "/" is abroad."""
    out = []
    for i, mark in enumerate(marks.replace("/", "")):
        ok = {"+": True, "?": None}.get(mark, False)
        abroad = "/" in marks and i >= marks.index("/")
        country, home = ("DE" if i % 2 else "NL", False) if abroad else ("RU", True)
        out.append(
            Word(country, f"City {i}", 64500 + start + i, f"Net {i}", home, ok, 20 + i if ok else None, mark == "x")
        )
    return out


def twice(marks: str) -> str:
    return verdict(merge(words(marks), [w for w in words(marks) if not w.ok]))


@pytest.mark.parametrize(
    ("marks", "code"),
    [
        pytest.param("---------/++", "closed", id="nobody in Russia, abroad yes"),
        pytest.param("---------/+-", "closed", id="one answer abroad is enough to know that it is alive"),
        pytest.param("xxxxxxxxx/++", "closed", id="turned down on the way is closed too"),
        pytest.param("++++++---/++", "partly", id="a part of the networks"),
        pytest.param("+--------/++", "partly", id="one network of nine"),
        pytest.param("+++++++++/++", "open", id="everywhere"),
        pytest.param("++++++++-/++", "open", id="one silent network is no sign"),
        pytest.param("+++++++++/--", "open", id="only abroad is closed: it works"),
        pytest.param("---------/--", "nowhere", id="nobody"),
        pytest.param("xxxxxxxxx/xx", "nowhere", id="the port is closed"),
        pytest.param("---------/-?", "unknown", id="one silent network abroad is not enough to say that it is off"),
        pytest.param("---------/??", "unknown", id="nothing from abroad"),
        pytest.param("---??????/++", "unknown", id="too few in Russia"),
        pytest.param("+++??????/++", "unknown", id="too few in Russia, though they answer"),
        pytest.param("----?????/++", "closed", id="four are enough"),
        pytest.param("", "unknown", id="no probes at all"),
    ],
)  # fmt: skip
def test_verdict(marks: str, code: str) -> None:
    assert twice(marks) == code


def test_silence_counts_only_after_two_rounds() -> None:
    first = words("---------/++")
    assert verdict(merge(first, [])) == "unknown"
    assert verdict(merge(first, words("?????????"))) == "unknown"
    nets = merge(first, words("+++------"))
    assert verdict(nets) == "partly"
    assert [net.ok for net in nets][:9] == [True] * 3 + [False] * 6


def test_two_probes_of_one_network_are_one_network() -> None:
    same = Word("RU", "Moscow", 64500, "Net", True, False)
    other = words("+++++/++", start=10)
    nets = merge([same, same, *other], [same, same])
    assert (len(nets), verdict(nets)) == (8, "open")
    answered = Word("RU", "Moscow", 64500, "Net", True, True, 30)
    assert verdict(merge([same, answered, *other], [])) == "open"
    elsewhere = Word("RU", "Kazan", 64500, "Net", True, False)
    assert verdict(merge([same, elsewhere, *other], [same, elsewhere])) == "open", "the same operator in two cities"


def test_the_list_names_the_fastest_answer_and_a_refusal() -> None:
    nets = [net.as_dict() for net in merge(words("+x/+"), words("+x"))]
    assert nets[0] == {
        "country": "RU", "city": "City 0", "network": "Net 0", "home": True, "ok": True, "ms": 20, "refused": False,
    }  # fmt: skip
    assert (nets[1]["ok"], nets[1]["ms"], nets[1]["refused"]) == (False, None, True)


def _server(*protos: str, status: str = "offline", silent_for: float = HOUR, **evidence: Any) -> m.Server:
    """A server that answered the Hub for the last time `silent_for` seconds ago."""
    server = m.Server(
        id="s", owner_user_id="o", name="Amsterdam", provider="x", ip="203.0.113.1", ssh_port="22", status=status,
        protection_mode="normal",
    )  # fmt: skip
    server.protocols = [
        m.ServerProtocol(proto=p, vendor="amnezia", installed=True, running=True, port="443")
        for p in protos or ("xray", "awg")
    ]
    last = NOW - silent_for
    path = [{"at": last, "ok": True, "lost": 0}, *({"at": last + i, "ok": False, "lost": 0} for i in (120, 240, 360))]
    server.probe_evidence = {"tcp": {"at": NOW, "lastSuccessAt": last}, "path": path, "outside": evidence}
    return server


def _result(code: str, ago: float = 60, proto: str = "xray", port: int = 443) -> dict[str, Any]:
    return {"at": NOW - ago, "code": code, "proto": proto, "port": port, "nets": []}


def silent(device: str, *protos: str) -> list[Sighting]:
    return [Sighting(device, "other", p, False, NOW - 2 * HOUR, NOW - 60) for p in protos or ("xray", "awg")]


@pytest.mark.parametrize(
    ("code", "one", "two"),
    [
        (None, "off", "off"),
        ("unknown", "off", "off"),
        ("nowhere", "off", "off"),
        ("closed", "blocked", "blocked"),
        ("partly", "one", "blocked"),
        ("open", "one", "blocked"),
    ],
)
def test_the_check_corrects_off(code: str | None, one: str, two: str) -> None:
    server = _server(**({"result": _result(code)} if code else {}))
    elsewhere = code if code != "unknown" else None
    for seen, expected in ((silent("a"), one), ([*silent("a"), *silent("b")], two)):
        found = conclude(server, seen, NOW)
        assert found is not None
        assert (found["code"], found["outside"], found["hubSees"]) == (expected, elsewhere, False)
    assert blocked_on(server, [*silent("a"), *silent("b")]) == [], "the check only speaks, the apps get nothing from it"


def test_the_words_of_the_family_stay_the_main_ones() -> None:
    server = _server(status="online", result=_result("closed"))
    heard = Sighting("c", "other", "xray", True, NOW - 60, NOW - 60)
    found = conclude(server, [heard], NOW)
    assert found is not None
    assert found["code"] == "fine"
    found = conclude(server, [heard, *silent("a"), *silent("b")], NOW)
    assert found is not None
    assert found["code"] == "some"
    assert conclude(server, [], NOW) is None


@pytest.mark.parametrize(
    ("server", "fresh"),
    [
        pytest.param(_server(result=_result("closed")), True, id="made during this silence"),
        pytest.param(_server(result=_result("closed", ago=2 * HOUR)), False, id="made before it"),
        pytest.param(_server(status="online", result=_result("closed", ago=2 * HOUR)), True, id="the hub sees it"),
        pytest.param(_server(status="online", result=_result("closed", ago=25 * HOUR)), False, id="yesterday"),
        pytest.param(_server(silent_for=48 * HOUR, result=_result("closed", ago=25 * HOUR)), False, id="long ago"),
        pytest.param(_server(result=_result("closed", port=8443)), False, id="another port"),
        pytest.param(_server("awg", result=_result("closed")), False, id="that VPN is gone"),
    ],
)
def test_the_age_of_a_check(server: m.Server, fresh: bool) -> None:
    found = outside(server, NOW)["result"]
    assert (found["fresh"], found["code"]) == (fresh, "closed")
    if server.status == "offline":
        reach = conclude(server, [*silent("a", "xray", "awg"), *silent("b", "xray", "awg")], NOW)
        assert reach is not None
        assert reach["code"] == ("blocked" if fresh else "off")


def test_the_next_look_of_the_monitor_keeps_the_check() -> None:
    server = _server(result=_result("closed"))
    record_probe(server, ProbeResult(False, None, "таймаут"), NOW)
    assert outside(server, NOW)["result"]["fresh"] is True
    record_probe(server, ProbeResult(True, 5, "SSH"), NOW + 60)
    record_probe(server, ProbeResult(False, None, "таймаут"), NOW + 120)
    assert outside(server, NOW + 120)["result"]["fresh"] is False, "a new silence is another event"


def test_what_is_asked_about() -> None:
    assert outside_target(_server("awg", "xray")) == ("xray", 443)
    assert outside_target(_server("awg", "hysteria2")) == ("ssh", 22), "UDP cannot be asked"
    assert outside_target(_server("outline")) == ("outline", 443)
    stopped = _server("xray", "outline")
    stopped.protocols[0].running = False
    assert outside_target(stopped) == ("outline", 443)
    stopped.protocols[1].port = ""
    stopped.ssh_port = "2222"
    assert outside_target(stopped) == ("ssh", 2222)


def _changed(**fields: Any) -> m.Server:
    server = _server()
    for name, value in fields.items():
        setattr(server, name, value)
    return server


@pytest.mark.parametrize(
    ("server", "due"),
    [
        pytest.param(_server(), True, id="it has fallen silent"),
        pytest.param(_changed(status="online"), False, id="the way is bad, the server is not"),
        pytest.param(_changed(archived_at=NOW), False, id="archived"),
        pytest.param(_changed(protection_mode="isolated"), False, id="isolated"),
        pytest.param(_changed(protection_mode="locked"), True, id="locked: looking is allowed"),
        pytest.param(_changed(system_update={"phase": "restarting"}), False, id="its system is updated"),
        pytest.param(_changed(probe_evidence=None), False, id="never looked at"),
        pytest.param(
            _changed(probe_evidence={"path": [{"at": NOW - i, "ok": False, "lost": 0} for i in range(5)]}),
            False,
            id="it has never answered: a mistake in the address",
        ),
        pytest.param(_server(startedAt=NOW - 60, runningSince=NOW - 60), False, id="on its way"),
        pytest.param(_server(silent_for=3 * HOUR, result=_result("closed", ago=2 * HOUR)), False, id="known already"),
        pytest.param(
            _server(result=_result("closed", ago=2 * HOUR), startedAt=NOW - 2 * HOUR), True, id="known about another"
        ),
        pytest.param(_server(result=_result("open", ago=1900 + HOUR), startedAt=NOW - 1900), False, id="a pause"),
        pytest.param(
            _server(silent_for=9 * HOUR, silence=NOW - 9 * HOUR, tries=1, startedAt=NOW - AUTO_PAUSE),
            True,
            id="the first try has failed",
        ),
        pytest.param(
            _server(silent_for=9 * HOUR, silence=NOW - 9 * HOUR, tries=AUTO_TRIES, startedAt=NOW - AUTO_PAUSE),
            False,
            id="enough tries",
        ),
        pytest.param(
            _server(silent_for=3 * HOUR, result=_result("unknown", ago=2 * HOUR), startedAt=NOW - 2 * HOUR),
            True,
            id="nothing came out of it",
        ),
    ],
)
def test_when_the_hub_asks_by_itself(server: m.Server, due: bool) -> None:
    assert is_due(server, NOW) is due


def test_two_silent_looks_are_not_enough() -> None:
    server = _server()
    assert server.probe_evidence is not None
    server.probe_evidence = {**server.probe_evidence, "path": server.probe_evidence["path"][:3]}
    assert is_due(server, NOW) is False
