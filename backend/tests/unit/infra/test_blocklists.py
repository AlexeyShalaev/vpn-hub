"""Lists of ads and fraud that the hub makes for the apps."""

from __future__ import annotations

import gzip
import io
import json
import urllib.error
import urllib.request
from pathlib import Path

import pytest

from vpnhub.api.config import Settings
from vpnhub.infra import blocklists
from vpnhub.infra.blocklists import ADS, FRAUD, BlocklistStore, Source, clean, names_of_cbr, names_of_lines

pytestmark = pytest.mark.unit

DAY = 86400
NOW = 1_766_000_000


def _many(word: str, count: int) -> str:
    return "".join(f"{word}{i}.example\n" for i in range(count))


@pytest.fixture
def web(monkeypatch: pytest.MonkeyPatch) -> dict[str, str | Exception]:
    """The internet with two sources of fraud and one of ads."""
    monkeypatch.setattr(
        blocklists,
        "SOURCES",
        tuple(Source(i, kind, f"https://{i}.example/list", i, 10, 1000) for i, kind in
              (("ads", ADS), ("one", FRAUD), ("two", FRAUD))),
    )  # fmt: skip
    pages: dict[str, str | Exception] = {
        "https://ads.example/list": "# comment\n" + _many("ad", 20),
        "https://one.example/list": _many("one", 20),
        "https://two.example/list": _many("two", 20),
    }

    def fake(url: str, _limit: int) -> str:
        page = pages[url]
        if isinstance(page, Exception):
            raise page
        return page

    monkeypatch.setattr(blocklists, "download", fake)
    return pages


@pytest.fixture
def store(tmp_path: Path) -> BlocklistStore:
    file = tmp_path / "providers.yaml"
    return BlocklistStore(Settings(_env_file=None, providers_file=str(file), base_url="https://hub.home.example"))


def _names(store: BlocklistStore, name: str) -> list[str]:
    found = store.packed(name)
    assert found is not None
    return [line for line in gzip.decompress(found[0]).decode().splitlines() if not line.startswith("#")]


def test__names__only_real_ones() -> None:
    lines = ["Ads.Example", "# x", "", "10.0.0.1", "*.a.example", "localhost", "a b.example", "-a.example", "<html>"]
    assert names_of_lines("\n".join([*lines, "xn--80ak6aa92e.xn--p1ai"])) == {"ads.example", "xn--80ak6aa92e.xn--p1ai"}


def test__names_of_the_bank__only_pyramids_and_whole_sites() -> None:
    pyramid = "Признаки финансовой пирамиды"
    entries = [
        {"Sign": pyramid, "Site": "https://www.Bad.example, vk.com/club1\nдоход.рф"},
        {"Sign": pyramid, "Site": "gone.example", "Closed": "2026-01-01"},
        {"Sign": "Признаки нелегального профессионального участника", "Site": "broker.example"},
        {"Sign": None, "Site": None},
        {"Sign": pyramid, "Site": ""},
    ]
    assert names_of_cbr(json.dumps({"RC": entries})) == {"bad.example", "xn--d1aa3aa8a.xn--p1ai"}


def test__clean__never_what_must_stay_open() -> None:
    names = {"sberbank.ru", "co.uk", "home.example", "hub.home.example", "ads.home.example",
             "bad.example.net", "a.bad.example.net"}  # fmt: skip
    assert clean(names, "hub.home.example", fraud=False) == ["ads.home.example", "bad.example.net"]
    # fraud inside a bank is a mistake of the list, an ad of a bank is an ad
    assert clean({"x.sberbank.ru", "gosuslugi.ru", "x.gosuslugi.ru"}, "", fraud=True) == []
    assert clean({"x.sberbank.ru"}, "", fraud=False) == ["x.sberbank.ru"]


def test__refresh__two_lists_and_nothing_before_a_day_has_passed(store: BlocklistStore, web: dict) -> None:
    assert store.lists() == {}
    assert store.packed(FRAUD) is None
    assert store.refresh(NOW) == {}
    lists = store.lists()
    assert (lists[ADS]["count"], lists[FRAUD]["count"], lists[FRAUD]["at"]) == (20, 40, NOW)
    assert "one3.example" in _names(store, FRAUD)
    for page in web:
        web[page] = _many("new", 20)
    store.refresh(NOW + 3600)
    assert store.lists() == lists
    store.refresh(NOW + DAY)
    assert _names(store, FRAUD) == _names(store, ADS)
    assert store.lists()[FRAUD]["digest"] != lists[FRAUD]["digest"]
    # one file for every list, and the copies of the sources
    assert len(list(store.dir.glob("*.gz"))) == 5


@pytest.mark.parametrize(
    "bad",
    [
        urllib.error.URLError("no route"), TimeoutError(), "<html>Not found</html>", "",
        _many("one", 9), _many("one", 41), _many("one", 1001),
    ],
)  # fmt: skip
def test__refresh__a_bad_source_keeps_its_last_copy(store: BlocklistStore, web: dict, bad: str | Exception) -> None:
    store.refresh(NOW)
    web["https://one.example/list"] = bad
    web["https://two.example/list"] = _many("fresh", 20)
    assert list(store.refresh(NOW + DAY)) == ["one"]
    assert {"one3.example", "fresh3.example"} <= set(_names(store, FRAUD))
    web["https://one.example/list"] = _many("one", 30)
    assert store.refresh(NOW + DAY + 3600) == {}  # it is asked again before the day is over
    assert store.lists()[FRAUD]["count"] == 50


def test__refresh__an_old_copy_gives_way_to_a_list_that_has_changed_a_lot(store: BlocklistStore, web: dict) -> None:
    store.refresh(NOW)
    web["https://one.example/list"] = _many("one", 100)
    assert store.refresh(NOW + 15 * DAY) == {}
    assert store.lists()[FRAUD]["count"] == 120


def test__damaged_files__are_made_anew(store: BlocklistStore, web: dict) -> None:
    store.refresh(NOW)
    (store.dir / "source-one.gz").write_bytes(b"\x1f\x8bbroken")
    (store.dir / f"fraud-{store.lists()[FRAUD]['digest']}.gz").unlink()
    assert store.packed(FRAUD) is None
    store.refresh(NOW + 3600)
    assert store.lists()[FRAUD]["count"] == 20  # the other source is still good
    (store.dir / "meta.json").write_text("{", encoding="utf-8")
    assert store.lists() == {}
    store.refresh(NOW + 3600)
    assert store.lists()[FRAUD]["count"] == 40


def test__packed__other_names(store: BlocklistStore, web: dict) -> None:
    store.refresh(NOW)
    for name in ("", "meta", "../providers", "source-one"):
        assert store.packed(name) is None


class _Answer(io.BytesIO):
    def __enter__(self) -> _Answer:
        return self

    def __exit__(self, *_: object) -> None:
        self.close()


def test__download__https_only_neutral_and_limited(monkeypatch: pytest.MonkeyPatch) -> None:
    asked: list[urllib.request.Request] = []

    def fake(_self: object, request: urllib.request.Request, timeout: float) -> _Answer:
        assert timeout
        asked.append(request)
        return _Answer(b"a.example\n" * 100)

    monkeypatch.setattr(urllib.request.OpenerDirector, "open", fake)
    assert blocklists.download("https://lists.example/x", 1000).startswith("a.example")
    assert "vpn" not in str(asked[0].headers).lower()
    with pytest.raises(ValueError, match="more than"):
        blocklists.download("https://lists.example/x", 999)
    with pytest.raises(urllib.error.URLError):
        blocklists.download("http://lists.example/x", 1000)
    with pytest.raises(urllib.error.URLError):
        blocklists._OnlyHttps().redirect_request(asked[0], None, 302, "", {}, "http://lists.example/x")
    monkeypatch.setattr(blocklists, "_DEADLINE", -1)
    with pytest.raises(TimeoutError):
        blocklists.download("https://lists.example/x", 1000)


def test__sources__are_different_and_encrypted() -> None:
    assert len({source.id for source in blocklists.SOURCES}) == len(blocklists.SOURCES)
    assert all(source.url.startswith("https://") for source in blocklists.SOURCES)
    assert {source.list for source in blocklists.SOURCES} == {ADS, FRAUD}
