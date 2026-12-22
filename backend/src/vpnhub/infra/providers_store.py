"""Файловый стор каталога провайдеров (YAML).

Дефолт в образе (`data/providers.default.yaml`) копируется в `VPNHUB_PROVIDERS_FILE` при первом
старте; дальше файл — источник правды, редактируется руками или из админки (один процесс).

Чтобы новые дефолтные провайдеры доезжали до существующих пользователей после обновления версии,
на старте вызывается `sync_default_providers()`: он ДОЛИВАЕТ новые дефолты по id (в конец), не трогая
правки/добавления/удаления пользователя. Уже «сиженные» дефолтные id хранит sibling-маркер
`<providers>.seeded.json`; для установок, поставленных ДО этой фичи (маркера нет), стартовый набор
берётся из `_PRE_MERGE_DEFAULT_IDS`, чтобы удалённые пользователем дефолты не воскресали.

Метаданные для поиска/фильтров каталога (`hq`, `countries`, `payments`, `blurbEn`) появились позже
базовых полей: у дефолтных провайдеров, записанных старой версией без этих КЛЮЧЕЙ, sync доливает их
из дефолта. Ключ, который уже есть в файле (даже пустой — значит, его очистил пользователь), не трогаем.
Исключение — значения прошлых дефолтов из `_SUPERSEDED`: пользователь их не менял, а они устарели.

Сведения об источнике карточки (`sourceUrl`, `checkedAt`, `testUrl`, `capabilities`, `noDataReason`/
`noDataReasonEn`) необязательны: в записи они есть, только если заданы, и доливаются sync так же.
`capabilities` — что панель умеет для провайдера: `catalog` (карточка), `priceRefresh` (сама обновляет
цены), `import` (ручной импорт реквизитов VPS), `managementApi` (API управления; сейчас не реализован).
"""

from __future__ import annotations

import copy
import json
import re
from pathlib import Path

import yaml

from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, NotFound

_DEFAULT = Path(__file__).resolve().parent.parent / "data" / "providers.default.yaml"

# Дефолтные провайдеры, поставлявшиеся ДО фичи мерджа-на-обновлении (до v0.10.0). Для существующих
# установок без маркера считаем их уже сиженными: тогда доливаются только более новые дефолты, а
# удалённые пользователем старые провайдеры не воскресают.
_PRE_MERGE_DEFAULT_IDS = frozenset({"firstbyte", "ufo", "ishosting", "ahost", "serverspace"})


# Способы оплаты, которые понимает UI каталога (фильтр и бейджи). Неизвестные значения отбрасываются.
PAYMENT_METHODS = ("ru_card", "sbp", "ru_wallet", "crypto", "card", "paypal", "bank", "local")
CAPABILITIES = ("catalog", "priceRefresh", "import", "managementApi")
_SOURCE_FIELDS = ("sourceUrl", "checkedAt", "testUrl", "capabilities", "noDataReason", "noDataReasonEn")
_META_FIELDS = ("hq", "countries", "payments", "blurbEn", *_SOURCE_FIELDS)
# Значения из дефолтов прошлых версий, которые стали неверными. Карточка, где такое значение осталось как
# было, получает нынешнее (или теряет поле, если его больше нет); правка пользователя не совпадёт и останется.
_SUPERSEDED: dict[str, dict[str, object]] = {
    "netcup": {
        "noDataReason": (
            "Цена зависит от срока (1, 12 или 24 месяца) и НДС страны. Проверенного парсера нет, официальный тест"
            " сети не подтверждён."
        ),
        "noDataReasonEn": (
            "The price depends on the term (1, 12 or 24 months) and country VAT. No verified parser; no official "
            "network test confirmed."
        ),
        "capabilities": ["catalog", "import"],
    },
    "aeza": {
        "noDataReason": (
            "Почасовая и месячная цена, класс CPU и наличие зависят от локации. Публичный API не проверен, "
            "парсера нет, официальный тест сети не подтверждён."
        ),
        "noDataReasonEn": (
            "Hourly and monthly prices, CPU class and stock depend on the location. No verified public API or "
            "parser; no official network test confirmed."
        ),
        "capabilities": ["catalog", "import"],
    },
    "fornex": {
        "noDataReason": "Тарифы x86-64 и ARM с вариантами конфигурации. Проверенного парсера публичных цен нет.",
        "noDataReasonEn": "x86-64 and ARM plans with configuration options. No verified parser for public prices.",
    },
    "bluevps": {
        "noDataReason": "ОС и IPv4 меняют цену конфигурации. Проверенного парсера нет.",
        "noDataReasonEn": "The OS and IPv4 change the configuration price. No verified parser.",
    },
    "landvps": {
        "noDataReason": (
            "Период и скидка выбираются при заказе. Проверенного парсера нет, официальный тест сети не подтверждён."
        ),
        "noDataReasonEn": (
            "The term and discount are chosen at checkout. No verified parser; no official network test confirmed."
        ),
    },
}
_COUNTRY_RE = re.compile(r"^[A-Z]{2}$")
_DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")


def _str_list(value: object) -> list[str]:
    """Список строк из YAML-списка или строки через запятую (форма админки)."""
    if value is None:
        return []
    if isinstance(value, str):
        parts = value.split(",")
    elif isinstance(value, (list, tuple, set)):
        parts = [str(v) for v in value]
    else:
        parts = [str(value)]
    return [p.strip() for p in parts if p.strip()]


def _countries(value: object) -> list[str]:
    # YAML 1.1 читает голый `NO` (Норвегия) в руками правленом файле как false — возвращаем код страны.
    if isinstance(value, (list, tuple)):
        value = ["NO" if v is False else v for v in value]
    out: list[str] = []
    for code in _str_list(value):
        up = code.upper()
        if _COUNTRY_RE.match(up) and up not in out:
            out.append(up)
    return out


def _payments(value: object) -> list[str]:
    wanted = {p.lower() for p in _str_list(value)}
    return [m for m in PAYMENT_METHODS if m in wanted]


def _https(value: object) -> str:
    url = str(value or "").strip()
    return url if url.startswith("https://") and not re.search(r"\s", url) else ""


def _source_meta(p: dict) -> dict:
    """Сведения об источнике, ключи которых есть в записи. Некорректное значение становится пустым.

    Пустой ключ остаётся в файле: так sync видит, что пользователь очистил поле, и не доливает дефолт.
    Наружу (API) пустые поля не отдаются — см. `_public`.
    """
    checked = str(p.get("checkedAt") or "").strip()  # YAML читает голую дату как date — str() вернёт ISO
    wanted = set(_str_list(p.get("capabilities")))
    meta = {
        "sourceUrl": _https(p.get("sourceUrl")),
        "checkedAt": checked if _DATE_RE.match(checked) else "",
        "testUrl": _https(p.get("testUrl")),
        "capabilities": [c for c in CAPABILITIES if c in wanted],
        "noDataReason": str(p.get("noDataReason") or "").strip(),
        "noDataReasonEn": str(p.get("noDataReasonEn") or "").strip(),
    }
    return {key: value for key, value in meta.items() if key in p}


def _public(item: dict) -> dict:
    """Запись для API: незаданные и очищенные сведения об источнике не передаются."""
    return {key: value for key, value in item.items() if value or key not in _SOURCE_FIELDS}


# libyaml (C) разбирает каталог из сотен провайдеров в разы быстрее чистого Python; без него — fallback
_Loader: type[yaml.SafeLoader] = getattr(yaml, "CSafeLoader", yaml.SafeLoader)
_Dumper: type[yaml.SafeDumper] = getattr(yaml, "CSafeDumper", yaml.SafeDumper)
# разобранный YAML по (путь, mtime, размер): каталог читается на каждый запрос, а меняется редко
_PARSE_CACHE: dict[Path, tuple[tuple[int, int], object]] = {}


def _load_yaml(path: Path) -> object:
    st = path.stat()
    stamp = (st.st_mtime_ns, st.st_size)
    cached = _PARSE_CACHE.get(path)
    if cached is not None and cached[0] == stamp:
        return copy.deepcopy(cached[1])
    data = yaml.load(path.read_text(encoding="utf-8"), Loader=_Loader)  # noqa: S506 — SafeLoader/CSafeLoader
    _PARSE_CACHE[path] = (stamp, data)
    return copy.deepcopy(data)


def _slug(name: str) -> str:
    s = re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")
    return s or "provider"


class ProviderStore:
    def __init__(self, settings: Settings) -> None:
        self.path = Path(settings.providers_file)
        self._seeded_path = self.path.with_name(f"{self.path.stem}.seeded.json")
        self._ensure()

    def _ensure(self) -> None:
        if not self.path.exists():
            self.path.parent.mkdir(parents=True, exist_ok=True)
            default = _DEFAULT.read_text(encoding="utf-8") if _DEFAULT.exists() else "[]\n"
            self.path.write_text(default, encoding="utf-8")

    def _default_items(self) -> list[dict]:
        try:
            data = _load_yaml(_DEFAULT) or []
        except Exception:
            data = []
        return [self._norm(p) for p in data if isinstance(p, dict)] if isinstance(data, list) else []

    def _read_seeded(self) -> set[str]:
        try:
            return {str(x) for x in json.loads(self._seeded_path.read_text(encoding="utf-8"))}
        except Exception:
            return set()

    def _write_seeded(self, ids: set[str]) -> None:
        try:
            self._seeded_path.write_text(json.dumps(sorted(ids)), encoding="utf-8")
        except OSError:
            pass

    def sync_default_providers(self) -> int:
        """Домердж новых дефолтных провайдеров (по id) в пользовательский файл. Возвращает число
        добавленных. Вызывать один раз на старте. Существующие/кастомные/удалённые записи не трогаем.
        """
        defaults = self._default_items()
        if not defaults:
            return 0
        all_ids = {d["id"] for d in defaults}
        # маркер есть → сиженные из него; маркера нет (установка до фичи) → берём базовый набор
        seeded = self._read_seeded() if self._seeded_path.exists() else set(_PRE_MERGE_DEFAULT_IDS)
        new_ids = all_ids - seeded
        items, backfilled = self._backfill_metadata(defaults)
        have = {p["id"] for p in items}
        appended = [d for d in defaults if d["id"] in new_ids and d["id"] not in have]
        if appended or backfilled:
            self._write(items + appended)
        self._write_seeded(all_ids | seeded)  # фиксируем маркер (в т.ч. первый раз)
        return len(appended)

    def _backfill_metadata(self, defaults: list[dict]) -> tuple[list[dict], bool]:
        """Долить метаданные дефолтов, которых в записи ещё нет, и заменить устаревшие (_SUPERSEDED)."""
        by_id = {d["id"]: d for d in defaults}
        items: list[dict] = []
        changed = False
        for raw in self._read_raw():
            item = self._norm(raw)
            default = by_id.get(item["id"])
            if default is not None:
                for field in _META_FIELDS:
                    if field not in raw and default.get(field):
                        item[field] = default[field]
                        changed = True
                for field, outdated in _SUPERSEDED.get(item["id"], {}).items():
                    if raw.get(field) != outdated or default.get(field) == outdated:
                        continue
                    if default.get(field):
                        item[field] = default[field]
                    else:
                        item.pop(field, None)
                    changed = True
            items.append(item)
        return items, changed

    @staticmethod
    def _norm(p: dict) -> dict:
        hq = str(p.get("hq") or "").strip().upper()
        return {
            "id": str(p.get("id") or _slug(str(p.get("name", "")))),
            "name": str(p.get("name", "")),
            "url": str(p.get("url", "")),
            "blurb": str(p.get("blurb", "")),
            "blurbEn": str(p.get("blurbEn") or ""),
            "tags": [str(t) for t in (p.get("tags") or [])],
            "hq": hq if _COUNTRY_RE.match(hq) else "",
            "countries": _countries(p.get("countries")),
            "payments": _payments(p.get("payments")),
            **_source_meta(p),
        }

    def _read_raw(self) -> list[dict]:
        try:
            data = _load_yaml(self.path) or []
        except Exception:
            data = []
        return [p for p in data if isinstance(p, dict)] if isinstance(data, list) else []

    def _read(self) -> list[dict]:
        return [self._norm(p) for p in self._read_raw()]

    def _write(self, items: list[dict]) -> None:
        text = yaml.dump(
            items, Dumper=_Dumper, allow_unicode=True, sort_keys=False, default_flow_style=None, width=4096
        )
        self.path.write_text(text, encoding="utf-8")
        _PARSE_CACHE.pop(self.path, None)  # mtime на некоторых ФС грубый — не доверяем ему сразу после записи

    def list(self) -> list[dict]:
        return [_public(p) for p in self._read()]

    def create(self, data: dict) -> dict:
        if not (data.get("name") or "").strip():
            raise BadRequest(key="provider.name_required")
        items = self._read()
        pid = (data.get("id") or _slug(str(data["name"]))).strip()
        if any(p["id"] == pid for p in items):
            pid = f"{pid}-{len(items) + 1}"
        item = self._norm({**data, "id": pid})
        items.append(item)
        self._write(items)
        return _public(item)

    def update(self, pid: str, data: dict) -> dict:
        items = self._read()
        for i, p in enumerate(items):
            if p["id"] == pid:
                items[i] = self._norm({**p, **data, "id": pid})
                self._write(items)
                return _public(items[i])
        raise NotFound(key="provider.not_found")

    def delete(self, pid: str) -> None:
        items = self._read()
        kept = [p for p in items if p["id"] != pid]
        if len(kept) == len(items):
            raise NotFound(key="provider.not_found")
        self._write(kept)
