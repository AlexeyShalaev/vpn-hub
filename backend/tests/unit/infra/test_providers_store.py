"""Юнит-тесты файлового стора каталога провайдеров (`ProviderStore`).

Стор пишет/читает YAML в `settings.providers_file`. Настройки собираем локально на `tmp_path`
(фикстура `settings` из conftest не имеет `providers_file` на tmp), провижининг тут не участвует.
"""

from __future__ import annotations

import datetime
import json
from pathlib import Path

import pytest
import yaml
from pytest_lazy_fixtures import lf

from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.provider_plans.keys import PLAN_SOURCES, _provider_key
from vpnhub.infra.providers_store import _DEFAULT, _PRE_MERGE_DEFAULT_IDS, _SUPERSEDED, ProviderStore

pytestmark = pytest.mark.unit


def _default_ids() -> list[str]:
    return [p["id"] for p in yaml.safe_load(_DEFAULT.read_text(encoding="utf-8")) if isinstance(p, dict)]


def _seeded_file(providers_path: Path) -> Path:
    return providers_path.with_name(f"{providers_path.stem}.seeded.json")


@pytest.fixture
def providers_path(tmp_path: Path) -> Path:
    """Путь к файлу каталога провайдеров внутри tmp_path."""
    return tmp_path / "providers.yaml"


@pytest.fixture
def local_settings(providers_path: Path) -> Settings:
    """Settings без env, с providers_file на tmp."""
    return Settings(_env_file=None, providers_file=str(providers_path))


@pytest.fixture
def empty_store(local_settings: Settings, providers_path: Path) -> ProviderStore:
    """Стор поверх заведомо пустого каталога (без дефолтного сида)."""
    # Файл уже существует и пуст → _ensure не станет копировать дефолт.
    providers_path.write_text("[]\n", encoding="utf-8")
    return ProviderStore(local_settings)


# --- _ensure --------------------------------------------------------------


def test__ensure__missing_file__creates_it(local_settings: Settings, providers_path: Path) -> None:
    """При отсутствии файла конструктор создаёт его."""
    # Arrange
    assert not providers_path.exists()
    # Act
    ProviderStore(local_settings)
    # Assert
    assert providers_path.exists()


def test__ensure__missing_file__seeds_default_catalog(local_settings: Settings) -> None:
    """Новый файл наполняется дефолтным каталогом (непустой список провайдеров)."""
    # Arrange
    store = ProviderStore(local_settings)
    # Act
    items = store.list()
    # Assert
    assert len(items) > 0
    assert any(p["id"] == "firstbyte" for p in items)


def test__ensure__existing_file__is_not_overwritten(local_settings: Settings, providers_path: Path) -> None:
    """Существующий файл не перезаписывается дефолтом при инициализации."""
    # Arrange
    providers_path.write_text("[]\n", encoding="utf-8")
    # Act
    store = ProviderStore(local_settings)
    # Assert
    assert store.list() == []


# --- _read: устойчивость к битым данным -----------------------------------


def test__list__broken_yaml__returns_empty(local_settings: Settings, providers_path: Path) -> None:
    """Битый YAML в файле не роняет чтение — _read ловит исключение и отдаёт []."""
    # Arrange — файл существует (⇒ _ensure не сидит дефолт), но содержит невалидный YAML
    providers_path.write_text("::: not : valid : yaml :::\n", encoding="utf-8")
    store = ProviderStore(local_settings)
    # Act
    result = store.list()
    # Assert
    assert result == []


def test__list__non_dict_elements__are_filtered_out(local_settings: Settings, providers_path: Path) -> None:
    """Не-dict элементы списка отбрасываются, нормализуются только объекты-провайдеры."""
    # Arrange — валидный YAML-список со скаляром и объектом
    providers_path.write_text(
        yaml.safe_dump(["просто строка", {"id": "ok", "name": "OK"}], allow_unicode=True),
        encoding="utf-8",
    )
    store = ProviderStore(local_settings)
    # Act
    result = store.list()
    # Assert
    assert [p["id"] for p in result] == ["ok"]


# --- create ---------------------------------------------------------------


@pytest.fixture
def blank_name() -> dict:
    """Данные без имени вовсе."""
    return {"url": "https://x"}


@pytest.fixture
def empty_name() -> dict:
    """Данные с пустым именем."""
    return {"name": ""}


@pytest.fixture
def whitespace_name() -> dict:
    """Данные с именем из одних пробелов."""
    return {"name": "   "}


@pytest.mark.parametrize(
    "data",
    [lf("blank_name"), lf("empty_name"), lf("whitespace_name")],
)
def test__create__missing_name__raises_bad_request(empty_store: ProviderStore, data: dict) -> None:
    """Создание без осмысленного имени → BadRequest."""
    # Arrange / Act / Assert
    with pytest.raises(BadRequest) as exc:
        empty_store.create(data)
    assert exc.value.http_status == 400


def test__create__no_id__generates_slug_id_from_name(empty_store: ProviderStore) -> None:
    """Без явного id генерится slug из имени."""
    # Arrange / Act
    item = empty_store.create({"name": "My Cool VPS!"})
    # Assert
    assert item["id"] == "my-cool-vps"


def test__create__duplicate_id__gets_suffix(empty_store: ProviderStore) -> None:
    """Повторный id получает числовой суффикс, а не затирает первый."""
    # Arrange
    first = empty_store.create({"name": "Acme"})
    # Act
    second = empty_store.create({"name": "Acme"})
    # Assert
    assert first["id"] == "acme"
    assert second["id"] == "acme-2"


def test__create__persists_fields_to_file(empty_store: ProviderStore, providers_path: Path) -> None:
    """Созданный провайдер записывается в YAML-файл со всеми полями."""
    # Arrange / Act
    empty_store.create({"name": "Acme", "url": "https://acme.example", "blurb": "хостинг", "tags": ["A"]})
    # Assert
    on_disk = yaml.safe_load(providers_path.read_text(encoding="utf-8"))
    assert on_disk == [
        {
            "id": "acme",
            "name": "Acme",
            "url": "https://acme.example",
            "blurb": "хостинг",
            "blurbEn": "",
            "tags": ["A"],
            "hq": "",
            "countries": [],
            "payments": [],
        }
    ]


# --- list -----------------------------------------------------------------


def test__list__after_create__round_trips_item(empty_store: ProviderStore) -> None:
    """Созданный элемент возвращается из list() без потерь."""
    # Arrange
    created = empty_store.create({"name": "RoundTrip", "url": "https://rt", "tags": ["x", "y"]})
    # Act
    items = empty_store.list()
    # Assert
    assert items == [created]


def test__list__reflects_new_store_instance(local_settings: Settings, empty_store: ProviderStore) -> None:
    """Данные читаются с диска: новый экземпляр стора видит созданный элемент."""
    # Arrange
    empty_store.create({"name": "Persisted"})
    # Act
    reopened = ProviderStore(local_settings)
    items = reopened.list()
    # Assert
    assert [p["id"] for p in items] == ["persisted"]


# --- update ---------------------------------------------------------------


def test__update__unknown_id__raises_not_found(empty_store: ProviderStore) -> None:
    """Обновление несуществующего id → NotFound."""
    # Arrange
    empty_store.create({"name": "Acme"})
    # Act / Assert
    with pytest.raises(NotFound) as exc:
        empty_store.update("nope", {"name": "X"})
    assert exc.value.http_status == 404


def test__update__existing_id__changes_fields(empty_store: ProviderStore) -> None:
    """Обновление меняет указанные поля, id остаётся прежним."""
    # Arrange
    empty_store.create({"name": "Acme", "url": "https://old", "blurb": "было"})
    # Act
    updated = empty_store.update("acme", {"url": "https://new", "blurb": "стало"})
    # Assert
    assert updated["id"] == "acme"
    assert updated["url"] == "https://new"
    assert updated["blurb"] == "стало"


def test__update__existing_id__persists_change(empty_store: ProviderStore, providers_path: Path) -> None:
    """Изменение сохраняется в файл (видно при чтении с диска)."""
    # Arrange
    empty_store.create({"name": "Acme", "url": "https://old"})
    # Act
    empty_store.update("acme", {"url": "https://new"})
    # Assert
    on_disk = yaml.safe_load(providers_path.read_text(encoding="utf-8"))
    assert on_disk[0]["url"] == "https://new"


def test__update__ignores_id_override_in_payload(empty_store: ProviderStore) -> None:
    """Попытка сменить id через payload игнорируется — обновляется по адресуемому id."""
    # Arrange
    empty_store.create({"name": "Acme"})
    # Act
    updated = empty_store.update("acme", {"id": "hacked", "name": "Acme 2"})
    # Assert
    assert updated["id"] == "acme"
    assert updated["name"] == "Acme 2"


# --- delete ---------------------------------------------------------------


def test__delete__unknown_id__raises_not_found(empty_store: ProviderStore) -> None:
    """Удаление несуществующего id → NotFound."""
    # Arrange
    empty_store.create({"name": "Acme"})
    # Act / Assert
    with pytest.raises(NotFound) as exc:
        empty_store.delete("nope")
    assert exc.value.http_status == 404


def test__delete__existing_id__removes_item(empty_store: ProviderStore) -> None:
    """Удаление существующего провайдера убирает его из каталога."""
    # Arrange
    empty_store.create({"name": "Keep"})
    empty_store.create({"name": "Drop"})
    # Act
    empty_store.delete("drop")
    # Assert
    assert [p["id"] for p in empty_store.list()] == ["keep"]


# --- _norm ----------------------------------------------------------------


@pytest.fixture
def tags_tuple() -> dict:
    """tags заданы кортежем."""
    return {"name": "T", "tags": ("a", "b")}


@pytest.fixture
def tags_ints() -> dict:
    """tags содержат нестроковые значения."""
    return {"name": "T", "tags": [1, 2]}


@pytest.fixture
def tags_none() -> dict:
    """tags отсутствуют (None)."""
    return {"name": "T", "tags": None}


@pytest.mark.parametrize(
    ("data", "expected_tags"),
    [
        (lf("tags_tuple"), ["a", "b"]),
        (lf("tags_ints"), ["1", "2"]),
        (lf("tags_none"), []),
    ],
)
def test__norm__tags__coerced_to_list_of_str(empty_store: ProviderStore, data: dict, expected_tags: list[str]) -> None:
    """tags любого вида приводятся к list[str]."""
    # Arrange / Act
    item = empty_store.create(data)
    # Assert
    assert item["tags"] == expected_tags
    assert all(isinstance(t, str) for t in item["tags"])


def test__norm__missing_optional_fields__defaults_to_empty_strings(empty_store: ProviderStore) -> None:
    """Отсутствующие url/blurb нормализуются в пустые строки."""
    # Arrange / Act
    item = empty_store.create({"name": "OnlyName"})
    # Assert
    assert item["url"] == ""
    assert item["blurb"] == ""


@pytest.mark.parametrize(
    ("countries", "expected"),
    [
        (["de", "NL", "de", "Germany", "U"], ["DE", "NL"]),
        ([False, "se"], ["NO", "SE"]),  # голый NO в YAML 1.1 = false
        ("us, fi ,xx1", ["US", "FI"]),
        (None, []),
    ],
)
def test__norm__countries__uppercased_deduped_and_validated(
    empty_store: ProviderStore, countries: object, expected: list[str]
) -> None:
    """Локации — ISO-коды стран: из списка или строки через запятую, мусор отбрасывается."""
    item = empty_store.create({"name": "T", "countries": countries})
    assert item["countries"] == expected


def test__norm__payments__known_methods_in_canonical_order(empty_store: ProviderStore) -> None:
    """Способы оплаты фильтруются по известному набору и идут в каноническом порядке."""
    item = empty_store.create({"name": "T", "payments": "crypto, SBP, gold, ru_card"})
    assert item["payments"] == ["ru_card", "sbp", "crypto"]


def test__norm__hq__must_be_country_code(empty_store: ProviderStore) -> None:
    """Страна компании — двухбуквенный код; иначе пусто."""
    assert empty_store.create({"name": "A", "hq": "ru"})["hq"] == "RU"
    assert empty_store.create({"name": "B", "hq": "Russia"})["hq"] == ""


# --- sync_default_providers (домердж новых дефолтов при обновлении версии) --------------------


def _write_catalog(providers_path: Path, ids: list[str]) -> None:
    providers_path.write_text(
        yaml.safe_dump([{"id": pid, "name": pid} for pid in ids], allow_unicode=True), encoding="utf-8"
    )


def test__sync__existing_install_no_marker__appends_new_defaults(
    local_settings: Settings, providers_path: Path
) -> None:
    """Существующая установка (файл со старыми дефолтами, маркера нет): новые дефолты доливаются."""
    _write_catalog(providers_path, sorted(_PRE_MERGE_DEFAULT_IDS))
    store = ProviderStore(local_settings)

    added = store.sync_default_providers()

    ids = [p["id"] for p in store.list()]
    new_ids = set(_default_ids()) - _PRE_MERGE_DEFAULT_IDS
    assert new_ids  # в дефолтном каталоге реально есть провайдеры новее базового набора
    assert added == len(new_ids)
    assert new_ids.issubset(ids)  # новые провайдеры появились
    assert _PRE_MERGE_DEFAULT_IDS.issubset(set(ids))  # старые сохранены


def test__sync__deleted_baseline_default__not_resurrected(local_settings: Settings, providers_path: Path) -> None:
    """Удалённый пользователем старый дефолт не воскресает, но новые дефолты всё равно доливаются."""
    _write_catalog(providers_path, sorted(_PRE_MERGE_DEFAULT_IDS - {"ufo"}))
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    ids = [p["id"] for p in store.list()]
    assert "ufo" not in ids
    assert (set(_default_ids()) - _PRE_MERGE_DEFAULT_IDS).issubset(set(ids))


def test__sync__fresh_install__no_merge_no_duplicates(local_settings: Settings) -> None:
    """Чистая установка: _ensure насидил полный дефолт → sync ничего не добавляет и не дублирует."""
    store = ProviderStore(local_settings)  # файла нет → сид полного дефолта
    before = [p["id"] for p in store.list()]

    added = store.sync_default_providers()

    after = [p["id"] for p in store.list()]
    assert added == 0
    assert after == before
    assert len(after) == len(set(after))


def test__sync__marker_all_seeded__is_noop(local_settings: Settings, providers_path: Path) -> None:
    """Если все дефолтные id уже в маркере — sync ничего не доливает (даже в пустой пользовательский файл)."""
    providers_path.write_text(yaml.safe_dump([{"id": "mine", "name": "Mine"}], allow_unicode=True), encoding="utf-8")
    _seeded_file(providers_path).write_text(json.dumps(_default_ids()), encoding="utf-8")
    store = ProviderStore(local_settings)

    added = store.sync_default_providers()

    assert added == 0
    assert [p["id"] for p in store.list()] == ["mine"]


def test__sync__preserves_user_edits(local_settings: Settings, providers_path: Path) -> None:
    """Правки пользователя в дефолтном провайдере сохраняются (доливаем только НОВЫЕ по id)."""
    providers_path.write_text(
        yaml.safe_dump([{"id": "firstbyte", "name": "My FB", "url": "https://custom"}], allow_unicode=True),
        encoding="utf-8",
    )
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    fb = next(p for p in store.list() if p["id"] == "firstbyte")
    assert fb["name"] == "My FB" and fb["url"] == "https://custom"


def test__sync__idempotent(local_settings: Settings, providers_path: Path) -> None:
    """Повторный вызов sync ничего не добавляет (маркер уже проставлен)."""
    _write_catalog(providers_path, sorted(_PRE_MERGE_DEFAULT_IDS))
    store = ProviderStore(local_settings)

    first = store.sync_default_providers()
    second = store.sync_default_providers()

    assert first > 0
    assert second == 0


def _default_by_id(pid: str) -> dict:
    return next(p for p in yaml.safe_load(_DEFAULT.read_text(encoding="utf-8")) if p.get("id") == pid)


def test__sync__backfills_missing_metadata_keys_of_defaults(local_settings: Settings, providers_path: Path) -> None:
    """Файл от старой версии (без ключей метаданных): у дефолтных провайдеров они доливаются из дефолта,
    а правки базовых полей и кастомные провайдеры не трогаются."""
    providers_path.write_text(
        yaml.safe_dump(
            [
                {"id": "firstbyte", "name": "My FB", "url": "https://custom", "blurb": "мой", "tags": []},
                {"id": "mine", "name": "Mine", "url": "", "blurb": "", "tags": []},
            ],
            allow_unicode=True,
        ),
        encoding="utf-8",
    )
    _seeded_file(providers_path).write_text(json.dumps(_default_ids()), encoding="utf-8")
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    items = {p["id"]: p for p in store.list()}
    default = _default_by_id("firstbyte")
    assert items["firstbyte"]["name"] == "My FB" and items["firstbyte"]["blurb"] == "мой"
    assert items["firstbyte"]["countries"] == default["countries"]
    assert items["firstbyte"]["payments"] == default["payments"]
    assert items["firstbyte"]["hq"] == default.get("hq", "")
    assert items["mine"]["countries"] == [] and items["mine"]["payments"] == []


def test__sync__keeps_metadata_cleared_by_user(local_settings: Settings, providers_path: Path) -> None:
    """Ключ есть, но пуст — пользователь очистил его сам: sync не доливает дефолт обратно."""
    providers_path.write_text(
        yaml.safe_dump([{"id": "firstbyte", "name": "FB", "countries": [], "payments": []}], allow_unicode=True),
        encoding="utf-8",
    )
    _seeded_file(providers_path).write_text(json.dumps(_default_ids()), encoding="utf-8")
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    fb = next(p for p in store.list() if p["id"] == "firstbyte")
    assert fb["countries"] == [] and fb["payments"] == []


def test__default_catalog__every_entry_is_complete_and_unique() -> None:
    """Дефолтный каталог: уникальные id, https-ссылка, оба описания и локации; коды/оплата валидны."""
    raw = yaml.safe_load(_DEFAULT.read_text(encoding="utf-8"))
    ids = [p["id"] for p in raw]
    assert len(ids) == len(set(ids))
    for p in raw:
        norm = ProviderStore._norm(p)
        assert norm["url"].startswith("https://"), p["id"]
        assert norm["blurb"] and norm["blurbEn"], p["id"]
        assert norm["countries"], p["id"]
        assert norm["countries"] == p["countries"], p["id"]  # в дефолте только валидные коды
        assert norm["payments"] == p["payments"], p["id"]  # и только известные способы оплаты
        assert norm["hq"] == p.get("hq", ""), p["id"]


def test__update__same_size_rewrite_is_not_served_from_parse_cache(empty_store: ProviderStore) -> None:
    """Каталог кэшируется по mtime/размеру файла; правка той же длины сразу после записи всё равно видна."""
    item = empty_store.create({"name": "Acme", "blurb": "aaaa"})
    empty_store.list()  # прогрели кэш разбора

    empty_store.update(item["id"], {"blurb": "bbbb"})

    assert empty_store.list()[0]["blurb"] == "bbbb"


def test__list__returns_independent_copies(empty_store: ProviderStore) -> None:
    """Кэш разбора не протекает наружу: правка результата list() не меняет следующий list()."""
    empty_store.create({"name": "Acme", "countries": ["DE"]})

    empty_store.list()[0]["countries"].append("NL")

    assert empty_store.list()[0]["countries"] == ["DE"]


def test_catalog_sources_present_and_distinct(local_settings: Settings) -> None:
    store = ProviderStore(local_settings)
    store.sync_default_providers()
    entries = {item["id"]: item for item in store.list()}
    assert entries["firstbyte"]["name"] == "FirstByte"
    assert entries["firstvds"]["name"] == "FirstVDS"
    for pid in ("mvps", "netcup", "fornex", "bluevps", "landvps", "aeza", "xorek", "edis-global"):
        assert entries[pid]["countries"]
        assert entries[pid]["url"].startswith("https://")
        assert entries[pid]["blurb"] and entries[pid]["blurbEn"]
    store.delete("landvps")
    assert store.sync_default_providers() == 0
    assert all(item["id"] != "landvps" for item in store.list())


_REVIEWED = ("firstbyte", "firstvds", "xorek", "edis-global", "aeza", "mvps", "netcup", "fornex", "bluevps", "landvps")


def _site(url: str) -> str:
    host = url.split("/")[2].lower()
    return ".".join(host.split(".")[-2:])


def test__default_catalog__reviewed_sources_are_data_with_capabilities() -> None:
    """Ссылка на источник, дата проверки и возможности хранятся в карточке; автоматическое обновление цен
    заявлено только у провайдеров из реестра живых тарифов, а у ручных есть причина на двух языках."""
    live = {src.id for src in PLAN_SOURCES}
    defaults = {p["id"]: ProviderStore._norm(p) for p in yaml.safe_load(_DEFAULT.read_text(encoding="utf-8"))}
    for pid in _REVIEWED:
        card = defaults[pid]
        assert card["checkedAt"] == "2026-12-21", pid
        assert _site(card["sourceUrl"]) == _site(card["url"]), pid  # источник на сайте самого провайдера
        assert "catalog" in card["capabilities"] and "import" in card["capabilities"], pid
        if "testUrl" in card:
            assert card["testUrl"].startswith("https://"), pid
        if _provider_key(pid) in live:
            assert "priceRefresh" in card["capabilities"] and "noDataReason" not in card, pid
        else:
            assert "priceRefresh" not in card["capabilities"], pid
            assert card["noDataReason"] and card["noDataReasonEn"], pid
    for pid, card in defaults.items():
        assert "managementApi" not in card.get("capabilities", []), pid  # API управления не реализован
        if "priceRefresh" in card.get("capabilities", []):
            assert _provider_key(pid) in live, pid
    assert defaults["firstbyte"]["sourceUrl"] != defaults["firstvds"]["sourceUrl"]


def test__norm__source_meta__drops_invalid_values_and_omits_empty(empty_store: ProviderStore) -> None:
    item = empty_store.create(
        {
            "name": "Acme",
            "sourceUrl": "http://insecure.example",
            "testUrl": "https://lg.acme.example/",
            "checkedAt": "21.12.2026",
            "capabilities": "catalog, priceRefresh, purchase",
            "noDataReason": "  ",
        }
    )
    assert item["testUrl"] == "https://lg.acme.example/"
    assert item["capabilities"] == ["catalog", "priceRefresh"]  # покупки нет и не будет
    assert not {"sourceUrl", "checkedAt", "noDataReason", "noDataReasonEn"} & set(item)
    assert ProviderStore._norm({"name": "A", "checkedAt": datetime.date(2026, 12, 21)})["checkedAt"] == "2026-12-21"


def test__sync__backfills_source_meta_and_keeps_local_overrides(local_settings: Settings, providers_path: Path) -> None:
    """Файл от прошлой версии получает сведения об источнике; правка пользователя (в т.ч. своя ссылка) остаётся."""
    providers_path.write_text(
        yaml.safe_dump(
            [
                {"id": "mvps", "name": "MVPS.net", "url": "https://www.mvps.net/", "blurb": "мой текст"},
                {"id": "fornex", "name": "Fornex", "sourceUrl": "https://fornex.com/ru/vps/"},
            ],
            allow_unicode=True,
        ),
        encoding="utf-8",
    )
    _seeded_file(providers_path).write_text(json.dumps(_default_ids()), encoding="utf-8")
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    items = {p["id"]: p for p in store.list()}
    assert items["mvps"]["blurb"] == "мой текст"
    assert items["mvps"]["sourceUrl"] == "https://www.mvps.net/vps/netherlands"
    assert items["mvps"]["testUrl"] == "https://www.mvps.net/speedtest/snl"
    assert items["mvps"]["capabilities"] == ["catalog", "priceRefresh", "import"]
    assert items["fornex"]["sourceUrl"] == "https://fornex.com/ru/vps/"  # своё значение не трогаем
    assert items["fornex"]["noDataReason"]  # а отсутствующие ключи доливаются
    store.update("mvps", {"name": "MVPS"})
    assert store.list()[0]["sourceUrl"] == "https://www.mvps.net/vps/netherlands"  # правка в админке не стирает


def test__sync__replaces_outdated_defaults_but_not_user_edits(local_settings: Settings, providers_path: Path) -> None:
    """Панель научилась загружать цены: прежняя «причина ручных цен» уходит, если её не меняли."""
    outdated = {pid: {"id": pid, "name": pid, **fields} for pid, fields in _SUPERSEDED.items()}
    outdated["aeza"] |= {"noDataReason": "моя заметка", "capabilities": ["catalog"]}
    providers_path.write_text(yaml.safe_dump(list(outdated.values()), allow_unicode=True), encoding="utf-8")
    _seeded_file(providers_path).write_text(json.dumps(_default_ids()), encoding="utf-8")
    store = ProviderStore(local_settings)

    store.sync_default_providers()

    items = {p["id"]: p for p in store.list()}
    assert items["netcup"]["capabilities"] == ["catalog", "priceRefresh", "import"]
    assert not {"noDataReason", "noDataReasonEn"} & set(items["netcup"])
    assert items["aeza"]["noDataReason"] == "моя заметка" and items["aeza"]["capabilities"] == ["catalog"]
    assert "noDataReasonEn" not in items["aeza"]
    defaults = {p["id"]: p for p in yaml.safe_load(_DEFAULT.read_text(encoding="utf-8"))}
    for pid in ("fornex", "bluevps", "landvps"):
        assert items[pid]["noDataReason"] == defaults[pid]["noDataReason"] != outdated[pid]["noDataReason"]
    before = providers_path.read_text(encoding="utf-8")
    store.sync_default_providers()
    assert providers_path.read_text(encoding="utf-8") == before


def test__sync__respects_source_fields_cleared_by_user(local_settings: Settings, providers_path: Path) -> None:
    """Очищенные пользователем сведения об источнике не возвращаются следующим sync и не видны в API."""
    store = ProviderStore(local_settings)
    store.sync_default_providers()

    cleared = store.update("mvps", {"testUrl": "", "capabilities": []})
    store.sync_default_providers()
    ProviderStore(local_settings).sync_default_providers()  # и после перезапуска

    mvps = next(p for p in store.list() if p["id"] == "mvps")
    assert "testUrl" not in cleared and "capabilities" not in cleared
    assert "testUrl" not in mvps and "capabilities" not in mvps
    assert mvps["sourceUrl"] == "https://www.mvps.net/vps/netherlands"  # остальное не тронуто
    on_disk = next(p for p in yaml.safe_load(providers_path.read_text(encoding="utf-8")) if p["id"] == "mvps")
    assert on_disk["testUrl"] == "" and on_disk["capabilities"] == []
