"""Ошибки серверов лежат в БД по-русски; на английском их отдаёт `localize`."""

from __future__ import annotations

import ast
import re
from pathlib import Path

import pytest

import vpnhub
from vpnhub.infra.provisioning import xray_edit
from vpnhub.infra.provisioning.errors import MESSAGES, localize, make
from vpnhub.infra.provisioning.remediation import FIXES

pytestmark = pytest.mark.unit

_CYRILLIC = re.compile("[а-яё]", re.IGNORECASE)
_RAISED = {"make", "ProvisioningError", "SshError", "ProtoTraffic"}


def _text(node: ast.AST) -> str:
    if isinstance(node, ast.JoinedStr):
        return "".join(str(part.value) if isinstance(part, ast.Constant) else "X" for part in node.values)
    return node.value if isinstance(node, ast.Constant) and isinstance(node.value, str) else ""


def _saved_texts() -> set[str]:
    """Каждый русский текст, который код может записать как ошибку сервера или сбора трафика."""
    root = Path(vpnhub.__file__).parent
    found = {*MESSAGES.values(), *xray_edit._FAILURES.values(), *(fix.fail_hint for fix in FIXES.values())}
    for path in [*(root / "infra" / "provisioning").rglob("*.py"), *(root / "services").glob("*.py")]:
        for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
            if isinstance(node, ast.Call):
                name = node.func.attr if isinstance(node.func, ast.Attribute) else getattr(node.func, "id", "")
                if name in _RAISED:
                    found |= {_text(arg) for arg in (*node.args, *(k.value for k in node.keywords))}
                elif name == "replace":
                    found |= {_text(k.value) for k in node.keywords if k.arg == "error"}
            elif isinstance(node, ast.Assign) and getattr(node.targets[0], "attr", "") == "traffic_error":
                found.add(_text(node.value))
    return {text for text in found if _CYRILLIC.search(text)}


def test__localize__leaves_no_russian_in_english() -> None:
    texts = _saved_texts()
    assert len(texts) > 80
    assert [t for t in sorted(texts) if _CYRILLIC.search(localize(t, "en") or "")] == []


@pytest.mark.parametrize(
    ("saved", "english"),
    [
        (str(make("docker_failed", "pull access denied")), "Docker error while building or starting the container"),
        (
            str(make("ssh", "Не удалось подключиться к 192.0.2.1: timed out")),
            "Could not connect to 192.0.2.1: timed out",
        ),
        (str(make("invalid_params", "H1: диапазон '9-5' должен быть возрастающим (a≤b)")), "H1: the range '9-5' must"),
        (str(make("invalid_params", "S1 должно быть в диапазоне [1, 1000]")), "S1 must be in the range [1, 1000]"),
    ],
)
def test__localize__keeps_code_and_details(saved: str, english: str) -> None:
    assert localize(saved, "ru") == saved
    result = localize(saved, "en") or ""
    assert english in result
    assert result.split(":")[0] == saved.split(":", maxsplit=1)[0]  # код ошибки не меняется


def test__localize__unknown_and_empty_texts_stay() -> None:
    assert localize("permission denied (publickey)", "en") == "permission denied (publickey)"
    assert localize(None, "en") is None
