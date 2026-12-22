"""Приёмка автоматических адаптеров тарифов: нормальный ответ, смена формата, пустой ответ, повторная
синхронизация и ошибка источника. Сеть не используется: подменяется только загрузка страницы/выгрузки."""

from __future__ import annotations

import io
import json
from collections.abc import Callable
from dataclasses import dataclass
from types import ModuleType
from typing import Any

import pytest

from tests.unit.infra.test_provider_plans import _nuxt_html
from vpnhub.infra import provider_plans
from vpnhub.infra.provider_plans import billmanager, whmcs
from vpnhub.infra.provider_plans.common import SourceFormatError
from vpnhub.infra.provider_plans.providers import aeza, firstbyte, mvps, netcup

pytestmark = pytest.mark.unit

_MVPS = """
<span><strong>Port:</strong> 1 Gbps shared</span>
<label for="plan18"><div><h3>VPS TEST</h3><div><strong>&euro;4.15</strong> EUR / month</div><ul>
<li>CPU Cores: 1</li><li>RAM: 2 GB</li><li>Disk space: 25 GB NVMe</li><li>IPs: 1</li><li>Bandwidth: 2 TB</li>
</ul></div></label>
<label for="plan19"><div><h3>VPS TEST 2</h3><div><strong>&euro;8.30</strong> EUR / month</div><ul>
<li>CPU Cores: 2</li><li>RAM: 4 GB</li><li>Disk space: 50 GB NVMe</li><li>IPs: 1</li><li>Bandwidth: 4 TB</li>
</ul></div></label>
"""

_FIRSTBYTE = """
<table class="table-transformer"><thead><tr><th>Тариф</th><th>Процессор</th><th>Оперативная память, MB</th>
<th>Диск SSD, GB</th><th>Канал</th><th>Страна</th><th>Цена, руб./мес.</th><th></th></tr></thead><tbody>
<tr><td>KVM-SSD-1</td><td>1vCPU</td><td>1024</td><td>20</td><td>200 Мб/с<br>4 Тб/мес</td>
<td><span data-title="Германия, Франкфурт"></span></td><td>249 ₽</td><td><a>заказать</a></td></tr>
<tr><td>KVM-SSD-2</td><td>2vCPU</td><td>2048</td><td>40</td><td>200 Мб/с<br>5 Тб/мес</td>
<td><span data-title="Нидерланды"></span></td><td>449 ₽</td><td><a>заказать</a></td></tr>
</tbody></table>
"""

_WHMCS = """
<div id="product1"><span id="product1-name">KVM SMART</span><ul><li>1 vCPU</li><li>1 GB RAM</li>
<li>15 GB SSD</li><li>1 TB Monthly Traffic</li><li>1 Gbps port</li></ul>
<div id="product1-price">Starting from EUR 4.99 Monthly</div></div>
<div id="product2"><span id="product2-name">KVM PRO</span><ul><li>2 vCPU</li><li>4 GB RAM</li>
<li>40 GB SSD</li><li>Unmetered traffic</li></ul>
<div id="product2-price">EUR 120.00 Annually EUR 10.00 Setup Fee</div></div>
"""


def _bm_plan(pid: int, name: str, cost: str) -> str:
    def addon(intname: str, limit: str, unit: str = "") -> str:
        measure = f"<measure>6</measure><measure><id>6</id><name>{unit}</name></measure>" if unit else ""
        return (
            f"<addon><name></name><addonlimit>{limit}</addonlimit>{measure}"
            f"<addon_itemtype_info><intname>{intname}</intname></addon_itemtype_info></addon>"
        )

    return (
        f"<pricelist><id>{pid}</id><name>{name}</name><active>on</active>"
        "<itemtype_info><intname>vds</intname></itemtype_info>"
        "<datacenter><id>3</id><name>Frankfurt (DE)</name></datacenter>"
        f'<price currency="RUB"><period cost="{cost}" type="month" length="1">monthly</period></price>'
        + addon("ncpu", "2")
        + addon("mem", "2048", "Mb")
        + addon("disc", "30", "Gb")
        + addon("ip", "1")
        + "</pricelist>"
    )


_BILLMANAGER = "<doc>" + _bm_plan(10, "VPS-1", "390.5000") + _bm_plan(11, "VPS-2", "690.0000") + "</doc>"


def _netcup_product(name: str, price: float, **changes: Any) -> dict[str, Any]:
    return {"name": name, "price": price, "availableToOrder": True, "soldOut": False, "includedIpv4": 0} | changes


def _netcup_page(*cards: tuple[str, str, list[dict[str, Any]]]) -> str:
    """Карточки (название, показанная цена, товары) и состояние страницы, как на витрине netcup."""
    specs = [("2 vCore", " (x86)"), ("4 GB", "RAM"), ("1 TB", "SSD"), (None, "Traffic included")]
    state = [
        {
            "title": title,
            "features": [{"highlightedText": bold, "description": text} for bold, text in specs],
            "productGroup": {"id": 1, "products": products},
        }
        for title, _, products in cards
    ]
    shown = "".join(
        '<span data-test="product-group-card-price-info">12 months contract period, from monthly</span>'
        f'<span data-test="product-group-card-price">€{price}</span>'
        '<span data-test="product-group-card-vat-note">(incl. 19% VAT)</span>'
        for _, price, _ in cards
    )
    return shown + _nuxt_html({"data": {"page": {"cards": state}}})


_NETCUP = _netcup_page(
    (
        "VPS 500 G12.5",
        "8.26",  # (6.44 + 0.50) × 1.19, netcup округляет вверх
        [
            _netcup_product("VPS 500 G12.5 iv 12M EU", 6.44),
            _netcup_product("VPS 500 G12.5 iv 12M NUE", 7.48),
            _netcup_product("VPS 500 G12.5 iv 12M AMS", 7.48, soldOut=True),
            _netcup_product("VPS 500 G12.5 iv 1M SIN", 16.2),
            _netcup_product("VPS 500 G12.5 12M NUE", 1.0),  # снятый вариант без «iv»
        ],
    ),
    ("VPS 1000 G12.5", "14.50", [_netcup_product("VPS 1000 G12.5 iv 12M EU", 11.68)]),
)


def _aeza_page(shown: str = "€ 5.93", **changes: Any) -> str:
    def node(nid: int, name: str, payload: dict, **extra: Any) -> dict[str, Any]:
        return {"id": nid, "name": name, "payload": payload, "isAvailable": True} | extra

    def plan(pid: int, name: str, month: int, **extra: Any) -> dict[str, Any]:
        specs = {"cpu": 1, "net": 25000, "ram": 2, "rom": 30}
        base = {"id": pid, "name": name, "parameters": specs, "isPublic": True, "isAvailable": True}
        return base | {"rawPrices": {"hour": 4, "month": month}, "firstPrices": {}} | extra

    dedicated = {"features": "1 IPv4 address,\nTraffic ∞"}
    page = {
        "locations": [
            node(17, "Moscow", {"code": "ru", "isDisabled": False}),
            node(75, "Warszaw", {"code": "pl", "isDisabled": False}),
            node(99, "Lab", {"code": "de", "isPrivate": True}),
        ],
        "groups": {
            "17": [
                node(2, "Shared", {}, localedPayload={"traffic": "∞", "ipv4": "1 address"}),
                node(43, "Promo", {}, localedPayload={}),
            ],
            "75": [node(76, "Dedicated", {"isDisabled": True}, localedPayload=dedicated)],
            "99": [node(98, "Shared", {})],
        },
        "plans": {
            "2": [plan(153, "MSKs-1", 593), plan(154, "MSKs-2", 1187, isPublic=False)],
            "43": [plan(269, "PROMO", 599, firstPrices={"month": 199})],
            "76": [plan(436, "WAW-1", 849)],
            "98": [plan(1, "LAB", 1)],
        },
    } | changes
    link = '<a href="https://my.aeza.net/order/vps/153" class="x">'
    return (
        f"<p>2<!-- --> GB</p><p>RAM</p><p>30<!-- --> GB</p><p>NVMe</p>{link}<p>€ 0.04</p><p>hour</p></a>"
        f"{link}<div><p>{shown}</p></div><p>month</p></a>"
        f'<script id="__NEXT_DATA__" type="application/json">{json.dumps({"props": {"pageProps": page}})}</script>'
    )


@dataclass
class _Source:
    """Что отдаёт подменённая загрузка: тело ответа или исключение."""

    body: str = ""
    error: BaseException | None = None

    def reply(self) -> str:
        if self.error is not None:
            raise self.error
        return self.body


def _install_storefront(module: ModuleType) -> Callable[[pytest.MonkeyPatch, _Source], None]:
    def install(mp: pytest.MonkeyPatch, src: _Source) -> None:
        async def get(url: str, timeout: float, *, redirects: bool = True, deadline: float | None = None) -> str:
            assert url == module._URL and not redirects and deadline
            return src.reply()

        mp.setattr(module, "_fetch_url", get)

    return install


def _install_firstbyte(mp: pytest.MonkeyPatch, src: _Source) -> None:
    async def get(url: str, timeout: float) -> str:
        body = src.reply()
        return body if url == "https://firstbyte.ru/vps-vds/kvm-ssd/" else "<html></html>"

    mp.setattr(firstbyte, "_fetch_url", get)


def _install_whmcs(mp: pytest.MonkeyPatch, src: _Source) -> None:
    async def get(url: str, timeout: float) -> str:
        return src.reply()

    mp.setattr(whmcs, "_fetch_browser_url", get)


def _install_billmanager(mp: pytest.MonkeyPatch, src: _Source) -> None:
    def open_export(url: str, timeout: float) -> io.BytesIO:
        return io.BytesIO(src.reply().encode())

    mp.setattr(billmanager, "_open_export", open_export)


@dataclass(frozen=True)
class _Adapter:
    pid: str
    install: Callable[[pytest.MonkeyPatch, _Source], None]
    normal: str
    changed: str  # та же витрина после смены разметки
    changed_reason: str  # как кэш помечает смену формата: ошибка разбора или «тарифов не нашлось»
    empty: str


ADAPTERS = (
    _Adapter(
        "mvps",
        _install_storefront(mvps),
        _MVPS,
        _MVPS.replace("/ month", "/ year"),
        "source_error",
        "<html></html>",
    ),
    _Adapter(
        "netcup",
        _install_storefront(netcup),
        _NETCUP,
        _NETCUP.replace("(incl. 19% VAT)", "(excl. VAT)"),
        "source_error",
        "<html></html>",
    ),
    _Adapter(
        "aeza",
        _install_storefront(aeza),
        _aeza_page(),
        _aeza_page(shown="$ 5.93"),
        "source_error",
        "<html></html>",
    ),
    _Adapter(
        "firstbyte", _install_firstbyte, _FIRSTBYTE, _FIRSTBYTE.replace("Цена", "Стоимость"), "source_error", "<p></p>"
    ),
    _Adapter("edis-global", _install_whmcs, _WHMCS, _WHMCS.replace("-name", "-title"), "empty", "<html></html>"),
    _Adapter(
        "xorek",
        _install_billmanager,
        _BILLMANAGER,
        _BILLMANAGER.replace("pricelist>", "tariff>"),
        "empty",
        "<doc></doc>",
    ),
    _Adapter("firstvds", _install_billmanager, _BILLMANAGER, _BILLMANAGER[:-20], "source_error", "<doc></doc>"),
)


@pytest.fixture(autouse=True)
def _always_refresh(monkeypatch: pytest.MonkeyPatch) -> None:
    provider_plans.clear_provider_plan_cache()
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_CACHE_TTL_S", 0)
    monkeypatch.setattr(provider_plans.cache, "_PROVIDER_PLANS_EMPTY_TTL_S", 0)


async def _plans(pid: str) -> list[dict[str, Any]]:
    return await provider_plans.plans_for(pid, with_status=True)


def _keys(rows: list[dict[str, Any]]) -> list[tuple[str, str]]:
    return [(r["id"], r["region"]) for r in rows]


@pytest.fixture(params=ADAPTERS, ids=lambda a: a.pid)
def adapter(request: pytest.FixtureRequest, monkeypatch: pytest.MonkeyPatch) -> tuple[_Adapter, _Source]:
    spec: _Adapter = request.param
    src = _Source(spec.normal)
    spec.install(monkeypatch, src)
    return spec, src


async def test_normal_response(adapter: tuple[_Adapter, _Source]) -> None:
    spec, _ = adapter
    rows = await _plans(spec.pid)
    assert rows and {r["staleReason"] for r in rows} == {None}
    for row in rows:
        assert row["id"].startswith(("mvps-nl-", "fb-", f"{spec.pid}-"))
        assert row["price"] > 0 and isinstance(row["priceDecimal"], str)
        assert float(row["priceDecimal"]) == pytest.approx(row["price"])
        assert row["cpu"] > 0 and row["ramGb"] > 0 and row["diskGb"] > 0 and row["currency"]


async def test_resync_gives_identical_ids_without_duplicates(adapter: tuple[_Adapter, _Source]) -> None:
    spec, _ = adapter
    first = await _plans(spec.pid)
    second = await _plans(spec.pid)
    assert _keys(first) == _keys(second)
    assert len(set(_keys(second))) == len(second)
    assert {r["staleReason"] for r in second} == {None}
    assert [{k: v for k, v in r.items() if k != "fetchedAt"} for r in first] == [
        {k: v for k, v in r.items() if k != "fetchedAt"} for r in second
    ]


async def test_changed_format_keeps_last_snapshot(adapter: tuple[_Adapter, _Source]) -> None:
    spec, src = adapter
    good = await _plans(spec.pid)
    src.body = spec.changed
    stale = await _plans(spec.pid)
    assert _keys(stale) == _keys(good)
    assert {r["staleReason"] for r in stale} == {spec.changed_reason}
    assert {r["fetchedAt"] for r in stale} == {good[0]["fetchedAt"]}


async def test_empty_response_keeps_last_snapshot(adapter: tuple[_Adapter, _Source]) -> None:
    spec, src = adapter
    good = await _plans(spec.pid)
    src.body = spec.empty
    stale = await _plans(spec.pid)
    assert _keys(stale) == _keys(good)
    assert {r["staleReason"] for r in stale} == {"empty"}


async def test_empty_response_without_snapshot_is_empty(adapter: tuple[_Adapter, _Source]) -> None:
    spec, src = adapter
    src.body = spec.empty
    assert await _plans(spec.pid) == []


async def test_source_error_keeps_last_snapshot(adapter: tuple[_Adapter, _Source]) -> None:
    spec, src = adapter
    good = await _plans(spec.pid)
    src.error = TimeoutError("timed out")
    stale = await _plans(spec.pid)
    assert _keys(stale) == _keys(good)
    assert {r["staleReason"] for r in stale} == {"source_error"}


def test_published_terms_reach_the_plan() -> None:
    page = provider_plans.WHMCS_STORES["edis-global"][0]
    smart, pro = sorted(provider_plans.parse_whmcs_page("edis-global", page, _WHMCS), key=lambda p: p["price"])
    assert (smart["priceDecimal"], smart["minTermMonths"], smart["trafficPeriod"]) == ("4.99", 1, "month")
    assert "setupFee" not in smart  # витрина не показала плату — не ноль, а неизвестно
    assert (pro["priceDecimal"], pro["minTermMonths"], pro["setupFee"]) == ("10", 12, "10")
    assert "trafficPeriod" not in pro  # безлимит
    source = provider_plans.BILLMANAGER_SOURCES["xorek"]
    first = provider_plans.parse_billmanager_export("xorek", source, _BILLMANAGER)[0]
    assert (first["priceDecimal"], first["ipv4Included"], first["country"]) == ("390.5", True, "DE")


def test_netcup_publishes_net_prices_with_their_terms() -> None:
    plans = {p["id"]: p for p in netcup.parse_netcup_plans(_NETCUP)}
    assert set(plans) == {f"netcup-vps-500-g12-5-iv-{tail}" for tail in ("12m-eu", "12m-nue", "12m-ams", "1m-sin")} | {
        "netcup-vps-1000-g12-5-iv-12m-eu"
    }
    nue = plans["netcup-vps-500-g12-5-iv-12m-nue"]
    assert (nue["name"], nue["region"], nue["country"]) == ("VPS 500 G12.5 12M", "Nuremberg", "DE")
    assert (nue["cpu"], nue["ramGb"], nue["diskGb"], nue["diskType"]) == (2, 4, 1024, "SSD")
    assert (nue["priceDecimal"], nue["minTermMonths"], nue["currency"]) == ("7.48", 12, "EUR")
    assert (nue["vatIncluded"], nue["vatRate"]) == (False, "19")
    assert (nue["ipv4Included"], nue["ipv4Price"]) == (False, "0.5")
    assert nue["trafficTb"] is None and "trafficKnown" not in nue
    assert plans["netcup-vps-500-g12-5-iv-12m-ams"]["available"] is False
    assert plans["netcup-vps-500-g12-5-iv-1m-sin"]["trafficKnown"] is False  # правила для Сингапура другие
    assert "country" not in plans["netcup-vps-500-g12-5-iv-12m-eu"]  # локацию выбирает провайдер


@pytest.mark.parametrize(
    "page",
    [
        _NETCUP.replace("€14.50", "€11.68"),  # карточка стала показывать нетто: доплата за IPv4 не сходится
        _NETCUP.replace("12 months contract", "36 months contract"),
        _NETCUP.replace("2 vCore", "2 ARM Core"),
        _NETCUP.replace('"soldOut"', '"sold"'),
    ],
)
def test_netcup_changed_page_is_a_format_error(page: str) -> None:
    with pytest.raises(SourceFormatError):
        netcup.parse_netcup_plans(page)


def test_aeza_reads_cents_and_stock_from_the_page_state() -> None:
    plans = {p["id"]: p for p in aeza.parse_aeza_plans(_aeza_page())}
    assert set(plans) == {"aeza-153", "aeza-269", "aeza-436"}  # скрытый тариф и закрытая локация не публикуются
    shared = plans["aeza-153"]
    assert (shared["name"], shared["region"], shared["country"]) == ("MSKs-1 Shared", "Moscow", "RU")
    assert (shared["priceDecimal"], shared["currency"], shared["period"]) == ("5.93", "EUR", "month")
    assert (shared["cpu"], shared["ramGb"], shared["diskGb"], shared["diskType"]) == (1, 2, 30, "NVMe")
    assert (shared["portMbps"], shared["ipv4Included"], shared["available"]) == (25000, True, True)
    assert "trafficKnown" not in shared and "vatIncluded" not in shared  # безлимит опубликован, НДС — нет
    promo = plans["aeza-269"]
    assert (promo["priceDecimal"], promo["promoPrice"], promo["trafficKnown"]) == ("5.99", "1.99", False)
    assert "ipv4Included" not in promo
    assert (plans["aeza-436"]["available"], plans["aeza-436"]["ipv4Included"]) == (False, True)


@pytest.mark.parametrize(
    "page",
    [
        _aeza_page(shown="€ 6.93"),  # карточка и состояние страницы разошлись
        _aeza_page().replace("order/vps/153", "order/vps/777"),  # единицы цены подтвердить нечем
        _aeza_page(plans=[]),
        _aeza_page().replace('"month": 593', '"month": 5.93'),
    ],
)
def test_aeza_changed_page_is_a_format_error(page: str) -> None:
    with pytest.raises(SourceFormatError):
        aeza.parse_aeza_plans(page)
