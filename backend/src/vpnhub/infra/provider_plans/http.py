"""HTTP-клиенты для загрузки публичных страниц провайдеров.

Все исходящие запросы каталога проходят через общий предел параллелизма (`MAX_CONCURRENT_REQUESTS`):
«Подобрать тариф» открывает сразу десятки провайдеров, у некоторых — десятки страниц, и без предела
панель разом открыла бы сотню соединений. Долгие потоковые выгрузки (прайс BILLmanager, до минуты)
идут под своим, меньшим пределом (`MAX_CONCURRENT_BULK`) и не занимают места обычных страниц. Курс ЦБ
для финансов (`fetch_direct`) пределом каталога не ограничен: подбор тарифов не должен задерживать его.
Общий срок запроса (`deadline`) отсчитывается с момента, когда запрос получил место, а не с постановки
в очередь. Ответ больше потолка размера не обрезается молча
(обрезанная страница разобралась бы как «меньше тарифов»), а считается ошибкой источника.
"""

from __future__ import annotations

import asyncio
import json
import ssl
import urllib.error
import urllib.parse
import urllib.request
import weakref
from collections.abc import Callable, Mapping
from concurrent.futures import ThreadPoolExecutor
from typing import Any, Literal

import certifi

Pool = Literal["page", "bulk"]

_USER_AGENT = "vpnhub-provider-plans/0.1 (+https://github.com/AlexeyShalaev/vpn-hub)"
_BROWSER_USER_AGENT = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
    "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

MAX_CONCURRENT_REQUESTS = 12  # одновременных запросов к сайтам провайдеров на весь процесс
MAX_CONCURRENT_BULK = 3  # одновременных долгих выгрузок (BILLmanager) — отдельно от обычных страниц
MAX_PAGE_BYTES = 2_500_000  # HTML-страница витрины
MAX_JSON_BYTES = 20_000_000  # JSON публичного API (у облаков — тысячи тарифов × регионов)


# Свой пул потоков для блокирующих загрузок у провайдеров. Общий пул asyncio на 1 vCPU — это ~5 потоков,
# а «Подобрать тариф» разом тянет полсотни провайдеров (у некоторых — десятки страниц): в общем пуле они
# выстроились бы в очередь и заодно заняли бы потоки остальной панели. Загрузки ждут сеть, а не CPU.
_IO_POOL = ThreadPoolExecutor(max_workers=24, thread_name_prefix="provider-plans")
# Семафоры на event loop: asyncio-примитив привязан к своему циклу (в тестах цикл у каждого теста свой).
_LIMITS: weakref.WeakKeyDictionary[asyncio.AbstractEventLoop, dict[str, asyncio.Semaphore]] = (
    weakref.WeakKeyDictionary()
)


class ResponseTooLargeError(OSError):
    """Ответ источника превысил потолок размера: страница не разбирается, кэш оставит прежний снимок."""


def page_gone(exc: BaseException) -> bool:
    """Страница снята с сайта (404/410): это отсутствие витрины, а не сбой источника."""
    return isinstance(exc, urllib.error.HTTPError) and exc.code in {404, 410}


async def run_io[T](fn: Callable[..., T], *args: object) -> T:
    """Выполнить блокирующую загрузку/разбор в пуле провайдеров, не занимая общий пул asyncio."""
    return await asyncio.get_running_loop().run_in_executor(_IO_POOL, fn, *args)


def _limit(pool: Pool) -> asyncio.Semaphore:
    pools = _LIMITS.setdefault(asyncio.get_running_loop(), {})
    if pool not in pools:
        pools[pool] = asyncio.Semaphore(MAX_CONCURRENT_BULK if pool == "bulk" else MAX_CONCURRENT_REQUESTS)
    return pools[pool]


async def run_net[T](fn: Callable[..., T], *args: object, pool: Pool = "page", deadline: float | None = None) -> T:
    """Как `run_io`, но для сетевого запроса: под пределом одновременных запросов своего пула.

    `deadline` — общий срок самого запроса; ожидание места в очереди в него не входит.
    """
    async with _limit(pool):
        if deadline is None:
            return await run_io(fn, *args)
        async with asyncio.timeout(deadline):
            return await run_io(fn, *args)


def read_capped(resp: Any, limit: int) -> bytes:
    """Тело ответа не длиннее `limit` байт; длиннее — `ResponseTooLargeError` (без молчаливой обрезки)."""
    data: bytes = resp.read(limit + 1)
    if len(data) > limit:
        raise ResponseTooLargeError(f"response exceeds {limit} bytes")
    return data


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: Any,
        code: int,
        msg: str,
        headers: Any,
        newurl: str,
    ) -> None:
        return None


def _text(resp: Any, limit: int) -> str:
    charset = resp.headers.get_content_charset() or "utf-8"
    return read_capped(resp, limit).decode(charset, "replace")


def _url_getter(url: str, timeout: float, redirects: bool) -> Callable[[], str]:
    def _get() -> str:
        req = urllib.request.Request(  # noqa: S310 — URL берётся из provider-констант/whitelist
            url,
            headers={
                "User-Agent": _USER_AGENT,
                "Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
            },
        )
        ctx = ssl.create_default_context(cafile=certifi.where())
        if not redirects:
            opener = urllib.request.build_opener(_NoRedirect, urllib.request.HTTPSHandler(context=ctx))
            with opener.open(req, timeout=timeout) as resp:
                return read_capped(resp, MAX_PAGE_BYTES).decode("utf-8")
        with urllib.request.urlopen(  # noqa: S310 — URL whitelist выше/в константах
            req, timeout=timeout, context=ctx
        ) as resp:
            return _text(resp, MAX_PAGE_BYTES)

    return _get


async def _fetch_url(url: str, timeout: float, *, redirects: bool = True, deadline: float | None = None) -> str:
    return await run_net(_url_getter(url, timeout, redirects), deadline=deadline)


async def fetch_direct(url: str, timeout: float) -> str:
    """GET вне пределов каталога — для запросов панели, которые не должны ждать подбора тарифов (курс ЦБ)."""
    return await run_io(_url_getter(url, timeout, True))


async def _fetch_browser_url(url: str, timeout: float) -> str:
    def _get() -> str:
        req = urllib.request.Request(  # noqa: S310 — URL берётся из provider-констант/whitelist
            url,
            headers={
                "User-Agent": _BROWSER_USER_AGENT,
                "Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
                "Accept-Language": "en-US,en;q=0.9",
            },
        )
        ctx = ssl.create_default_context(cafile=certifi.where())
        with urllib.request.urlopen(  # noqa: S310 — URL whitelist выше/в константах
            req, timeout=timeout, context=ctx
        ) as resp:
            return _text(resp, MAX_PAGE_BYTES)

    return await run_net(_get)


async def _post_form_url(url: str, form: Mapping[str, str], timeout: float) -> str:
    def _post() -> str:
        data = urllib.parse.urlencode(form).encode()
        req = urllib.request.Request(  # noqa: S310 — URL берётся из provider-констант/whitelist
            url,
            data=data,
            headers={
                "User-Agent": _USER_AGENT,
                "Accept": "application/json,text/javascript,*/*;q=0.8",
                "Content-Type": "application/x-www-form-urlencoded",
            },
        )
        ctx = ssl.create_default_context(cafile=certifi.where())
        with urllib.request.urlopen(  # noqa: S310 — URL whitelist выше/в константах
            req, timeout=timeout, context=ctx
        ) as resp:
            return _text(resp, MAX_PAGE_BYTES)

    return await run_net(_post)


async def _fetch_json(url: str, timeout: float) -> Any:
    """GET публичного JSON API провайдера (без авторизации) → разобранный JSON."""

    def _get() -> Any:
        req = urllib.request.Request(  # noqa: S310 — URL берётся из provider-констант/whitelist
            url,
            headers={"User-Agent": _USER_AGENT, "Accept": "application/json"},
        )
        ctx = ssl.create_default_context(cafile=certifi.where())
        with urllib.request.urlopen(  # noqa: S310 — URL whitelist выше/в константах
            req, timeout=timeout, context=ctx
        ) as resp:
            return json.loads(_text(resp, MAX_JSON_BYTES))

    return await run_net(_get)
