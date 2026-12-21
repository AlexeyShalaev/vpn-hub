"""Приёмка автоматических адаптеров тарифов: нормальный ответ, смена формата, пустой ответ, повторная
синхронизация и ошибка источника. Сеть не используется: подменяется только загрузка страницы/выгрузки."""

from __future__ import annotations

import io
from collections.abc import Callable
from dataclasses import dataclass
from typing import Any

import pytest

from vpnhub.infra import provider_plans
from vpnhub.infra.provider_plans import billmanager, whmcs
from vpnhub.infra.provider_plans.providers import firstbyte, mvps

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


@dataclass
class _Source:
    """Что отдаёт подменённая загрузка: тело ответа или исключение."""

    body: str = ""
    error: BaseException | None = None

    def reply(self) -> str:
        if self.error is not None:
            raise self.error
        return self.body


def _install_mvps(mp: pytest.MonkeyPatch, src: _Source) -> None:
    async def get(url: str, timeout: float, *, redirects: bool = True, deadline: float | None = None) -> str:
        return src.reply()

    mp.setattr(mvps, "_fetch_url", get)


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
    _Adapter("mvps", _install_mvps, _MVPS, _MVPS.replace("/ month", "/ year"), "source_error", "<html></html>"),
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
