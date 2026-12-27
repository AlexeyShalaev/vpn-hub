"""evidence.shaky: плохой путь до живого сервера отличается от перезапуска и от выключенного сервера."""

from __future__ import annotations

import pytest

from vpnhub.infra.db.orm import models as m
from vpnhub.infra.probe import ProbeResult
from vpnhub.services.evidence import PATH_CHECKS, record_probe, shaky

pytestmark = pytest.mark.unit

STEP = 120.0


def seen(checks: str) -> m.Server:
    """ "." ответил сразу, "l" ответил, потеряв соединения, "x" не ответил."""
    server = m.Server(status="online")
    for i, check in enumerate(checks):
        ok = check != "x"
        record_probe(
            server, ProbeResult(ok, 160 if ok else None, "SSH" if ok else "таймаут", int(check == "l")), i * STEP
        )
    return server


@pytest.mark.parametrize(
    ("checks", "found"),
    [
        ("...............", None),
        ("..l.......l....", None),  # редкая потеря бывает у всех
        (".....xxxxxx....", None),  # одно долгое молчание: перезапуск или работы у хостера
        ("..l.l.l..xxx", None),  # был плохой путь, а теперь сервер молчит совсем
        ("xxxxxxxxxxxxxxx", None),
        ("l.ll..l.l..l.l.", {"answered": 8, "checks": 15}),
        ("lxxlxl.xl", {"answered": 1, "checks": 9}),
        ("l.l.l.xx", {"answered": 3, "checks": 8}),
    ],
)
def test_what_counts_as_a_bad_path(checks: str, found: dict[str, int] | None) -> None:
    assert shaky(seen(checks), now=len(checks) * STEP) == found


def test_old_checks_are_forgotten() -> None:
    server = seen("l" * 40)
    assert server.probe_evidence is not None
    assert len(server.probe_evidence["path"]) == PATH_CHECKS
    assert shaky(server, now=40 * STEP) is not None
    assert shaky(server, now=40 * STEP + 86400) is None
    assert shaky(m.Server(status="online")) is None
