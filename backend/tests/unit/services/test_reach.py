"""What the words of the family's devices mean together: invented histories, one conclusion each."""

from __future__ import annotations

import pytest

from vpnhub.infra.db.orm import models as m
from vpnhub.services.diagnostics import ReachReport
from vpnhub.services.evidence import Sighting, blocked_on, conclude

NOW = 1_800_000_000.0
HOUR = 3600.0


def _server(*protos: str, status: str = "online", stopped: tuple[str, ...] = ()) -> m.Server:
    server = m.Server(id="s", owner_user_id="o", name="Amsterdam", provider="x", ip="203.0.113.1", status=status)
    server.protocols = [
        m.ServerProtocol(proto=p, vendor="amnezia", installed=True, running=p not in stopped)
        for p in protos or ("xray", "awg")
    ]
    return server


def silent(device: str, *protos: str, on: str = "other", since: float = 2 * HOUR, ago: float = 60) -> list[Sighting]:
    return [Sighting(device, on, p, False, NOW - since, NOW - ago) for p in protos or ("xray", "awg")]


def heard(device: str, *protos: str, on: str = "other", ago: float = 60) -> list[Sighting]:
    return [Sighting(device, on, p, True, NOW - ago, NOW - ago) for p in protos or ("xray",)]


@pytest.mark.parametrize(
    ("seen", "expected"),
    [
        pytest.param([], None, id="nobody said anything"),
        pytest.param([*heard("a"), *heard("b", on="mobile")], ("fine", [], 2), id="everybody is answered"),
        pytest.param([*silent("a"), *silent("b")], ("blocked", ["other"], 2), id="blocked for all"),
        pytest.param(
            [*silent("a", on="mobile"), *silent("b", on="mobile"), *heard("a"), *heard("c")],
            ("blocked", ["mobile"], 2),
            id="only on mobile internet",
        ),
        pytest.param(
            [*silent("a", on="mobile"), *silent("b")],
            ("blocked", ["mobile", "other"], 2),
            id="two networks",
        ),
        pytest.param([*silent("a"), *silent("a", on="mobile")], ("one", ["mobile", "other"], 1), id="one device twice"),
        pytest.param([*silent("a"), *heard("b")], ("one", ["other"], 1), id="one device"),
        pytest.param([*silent("a")], ("one", ["other"], 1), id="one device and nobody else"),
        pytest.param([*silent("a"), *silent("b"), *heard("c")], ("some", ["other"], 2), id="some providers"),
        pytest.param(
            [*silent("a"), *silent("b"), *heard("c", ago=5 * HOUR)],
            ("blocked", ["other"], 2),
            id="heard before that",
        ),
        pytest.param(
            [*silent("a", "xray"), *heard("a", "awg"), *silent("b", "xray"), *heard("b", "awg")],
            ("protocol", ["other"], 2),
            id="one protocol",
        ),
        pytest.param([*silent("a", "xray"), *heard("a", "awg")], ("one", ["other"], 1), id="one device, one protocol"),
        pytest.param(
            [*silent("a", "xray"), *heard("a", "awg"), *silent("b", "xray"), *heard("b", "awg"), *heard("c", "xray")],
            ("fine", [], 3),
            id="the protocol answers somebody",
        ),
        pytest.param(
            [*silent("a", since=300), *silent("b", since=300)], None, id="silent for five minutes: maybe a restart"
        ),
        pytest.param(
            [*silent("a", since=8 * HOUR, ago=7.9 * HOUR), *silent("b", since=8 * HOUR, ago=7.9 * HOUR)],
            None,
            id="a restart at night, and nobody has looked since",
        ),
        pytest.param([*silent("a", ago=25 * HOUR), *silent("b", ago=25 * HOUR)], None, id="old words"),
        pytest.param([*silent("a", "hysteria2"), *silent("b", "hysteria2")], None, id="the protocol was removed"),
    ],
)
def test_conclusion(seen, expected) -> None:
    found = conclude(_server(), seen, NOW)
    assert (found and (found["code"], found["networks"], found["devices"])) == expected


def test_conclusion_says_since_when_which_protocols_and_where_it_works() -> None:
    seen = [
        *silent("a", on="mobile", since=5 * HOUR),
        *silent("b", "xray", on="mobile", since=2 * HOUR),
        *heard("c", ago=30),
    ]
    assert conclude(_server(), seen, NOW) == {
        "code": "blocked",
        "networks": ["mobile"],
        "fineOn": ["other"],
        "unknownOn": [],
        "since": NOW - 5 * HOUR,
        "at": NOW - 30,
        "devices": 2,
        "of": 3,
        "protocols": ["awg", "xray"],
        "whole": True,
        "hubSees": True,
        "outside": None,
    }


def test_the_hub_does_not_see_the_server_either() -> None:
    found = conclude(_server(status="offline"), [*silent("a"), *silent("b")], NOW)
    assert found is not None
    assert (found["code"], found["hubSees"]) == ("off", False)


def test_stopped_protocols_are_no_block() -> None:
    seen = [*silent("a"), *silent("b")]
    found = conclude(_server(stopped=("xray", "awg")), seen, NOW)
    assert found is not None
    assert found["code"] == "stopped"
    found = conclude(_server(stopped=("xray",)), [*silent("a", "xray"), *heard("a", "awg"), *silent("b", "xray")], NOW)
    assert found is not None
    assert found["code"] == "stopped"


@pytest.mark.parametrize("change", [{"archived_at": 1.0}, {"system_update": {"phase": "restarting"}}])
def test_an_archived_or_restarting_server_says_nothing(change) -> None:
    server = _server()
    for name, value in change.items():
        setattr(server, name, value)
    assert conclude(server, [*silent("a"), *silent("b")], NOW) is None


def test_apps_are_told_only_about_a_block(monkeypatch) -> None:
    monkeypatch.setattr("vpnhub.services.evidence.time.time", lambda: NOW)
    lost = [*silent("a", on="mobile"), *silent("b", on="mobile")]
    assert blocked_on(_server(), lost) == ["mobile"]
    assert blocked_on(_server(status="offline"), lost) == []
    assert blocked_on(_server(), silent("a")) == []


@pytest.mark.parametrize(
    "raw",
    [
        "",
        "{",
        "[]",
        '{"v":2,"net":"mobile","rev":"r","seen":{}}',
        '{"v":1,"net":"Beeline","rev":"r","seen":{}}',
        '{"v":1,"net":"mobile","rev":"r","seen":{"s":{"xray":[-1,0,0]}}}',
        '{"v":1,"net":"mobile","rev":"r","seen":{"s":{"xray":[0,0]}}}',
        '{"v":1,"net":"mobile","rev":"r","seen":{"s":{"xray":[0,0,99999999]}}}',
        '{"v":1,"net":"mobile","rev":"r","seen":{}}' + " " * 9000,
    ],
)
def test_a_wrong_report_is_nothing(raw) -> None:
    assert ReachReport.read(raw) is None


def test_a_correct_report() -> None:
    report = ReachReport.read('{"v":1,"net":"mobile","rev":"r","seen":{"s":{"xray":[0,700,5],"awg":[80,1,1]}}}')
    assert report is not None
    assert report.seen == {"s": {"xray": (0, 700, 5), "awg": (80, 1, 1)}}
