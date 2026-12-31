"""Приложение показывает тех же хостеров, что и панель: список делает scripts/gen_hosters.py."""

import runpy
from pathlib import Path

_SCRIPT = Path(__file__).resolve().parents[4] / "scripts" / "gen_hosters.py"


def test_the_list_of_the_app_is_fresh():
    made = runpy.run_path(str(_SCRIPT))
    assert made["LIST"].read_text(encoding="utf-8") == made["build"](), "запустите make hosters"
