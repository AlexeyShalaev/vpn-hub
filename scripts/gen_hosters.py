#!/usr/bin/env python3
"""Сделать список хостеров для приложения из каталога панели.

Правда одна: `backend/src/vpnhub/data/providers.default.yaml`. Приложение берёт из неё только то, что показывает человеку,
который выбирает сервер ещё до хаба. После правки каталога запустите `make hosters` (или этот файл через uv в backend/).
"""

from __future__ import annotations

import json
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
CATALOG = ROOT / "backend/src/vpnhub/data/providers.default.yaml"
LIST = ROOT / "app/core/setup/hosters.json"


def build() -> str:
    hosters = [
        {name: one[name] for name in ("name", "url", "countries", "payments")}
        for one in yaml.safe_load(CATALOG.read_text(encoding="utf-8"))
    ]
    rows = ",\n".join(json.dumps(one, ensure_ascii=False, separators=(",", ":")) for one in hosters)
    return f"[\n{rows}\n]\n"


if __name__ == "__main__":
    LIST.write_text(build(), encoding="utf-8", newline="\n")
    print(f"{LIST.relative_to(ROOT)}: {LIST.stat().st_size // 1024} KB")
