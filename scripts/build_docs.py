#!/usr/bin/env python3
"""Собрать сайт документации: русский в `site/`, английский в `site/en/`.

У каждой страницы `docs/*.md` есть близнец в `docs-en/` с тем же именем. Сначала проверяем, что они не
разошлись: те же заголовки, картинки, ссылки, блоки кода. Правите одну страницу — поправьте и вторую.
`--check` только проверяет.
"""

from __future__ import annotations

import re
import shutil
import subprocess
import sys
import tomllib
from collections import Counter
from collections.abc import Iterator
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
RU, EN, SITE = ROOT / "docs", ROOT / "docs-en", ROOT / "site"


def shape(page: Path) -> dict[str, list[str]]:
    """Return what must be the same in both languages."""
    text = page.read_text(encoding="utf-8")
    code = re.compile(r"^[ \t]*(`{3,}).*?^[ \t]*\1[ \t]*$", re.M | re.S)
    prose = code.sub("", text)
    heads = re.findall(r"^(#+) .*?(\{ ?#[\w-]+ ?\})?$", prose, re.M)
    return {
        "headings": [level + mark.replace(" ", "") for level, mark in heads],
        "code blocks": [
            block.split("\n", 1)[0].strip().split(" title=")[0] for block in (m[0] for m in code.finditer(text))
        ],
        "links and pictures": sorted(
            re.findall(r"\]\(([^)\s]+)", prose.replace("amnezia.org/ru/", "amnezia.org/"))
        ),  # both languages there
        "notes and tabs": re.findall(r'^[ \t]*(?:(?:!!!|\?\?\?\+?) \w+|===(?= "))', prose, re.M),
        "table rows": [str(len(re.findall(r"^[ \t]*\|", prose, re.M)))],
    }


def nav(items: list[dict]) -> Iterator[str]:
    for item in items:
        for value in item.values():
            yield from ["(", *nav(value), ")"] if isinstance(value, list) else [value]


def differences() -> Iterator[str]:
    ru, en = ({str(p.relative_to(d)) for p in d.rglob("*.md")} - {"changelog.md"} for d in (RU, EN))
    yield from (f"docs-en/{name}: no such page" for name in sorted(ru - en))
    yield from (f"docs/{name}: no such page" for name in sorted(en - ru))
    for name in sorted(ru & en):
        for (what, a), b in zip(shape(RU / name).items(), shape(EN / name).values(), strict=True):
            if a != b:
                gone, extra = list((Counter(a) - Counter(b)).elements()), list((Counter(b) - Counter(a)).elements())
                yield f"{name}: {what} differ: only in Russian {gone}, only in English {extra}"
    a, b = (
        tomllib.loads((ROOT / f).read_text(encoding="utf-8"))["project"] for f in ("zensical.toml", "zensical.en.toml")
    )
    if list(nav(a["nav"])) != list(nav(b["nav"])):
        yield "zensical.toml and zensical.en.toml: the menus differ"
    if a["theme"]["features"] != b["theme"]["features"]:
        yield "zensical.toml and zensical.en.toml: the features differ"
    a, b = (
        re.findall(r"<[a-z][\w-]*", (ROOT / "overrides" / f).read_text(encoding="utf-8"))
        for f in ("home.html", "home.en.html")
    )
    if a[a.index("<div") :] != b[b.index("<div") :]:
        yield "overrides/home.html and home.en.html: the front pages differ"


def build() -> None:
    zensical = ["zensical"] if shutil.which("zensical") else ["uvx", "zensical"]
    subprocess.run([sys.executable, ROOT / "scripts/gen_changelog.py", "--site"], check=True)
    for config in ("zensical.toml", "zensical.en.toml"):
        subprocess.run([*zensical, "build", "--clean", "--strict", "-f", config], cwd=ROOT, check=True)
    shutil.copytree(RU / "assets/site", SITE / "en/assets/site")
    # Поисковикам: у страницы есть вариант на другом языке.
    address = tomllib.loads((ROOT / "zensical.toml").read_text(encoding="utf-8"))["project"]["site_url"]
    for folder in (SITE, SITE / "en"):
        sitemap = folder / "sitemap.xml"
        text = sitemap.read_text(encoding="utf-8").replace(
            "<urlset ", '<urlset xmlns:xhtml="http://www.w3.org/1999/xhtml" ', 1
        )

        def twins(loc: re.Match[str]) -> str:
            path = loc[1].removeprefix(address).removeprefix("en/")
            links = (
                f'<xhtml:link rel="alternate" hreflang="{lang}" href="{address}{sub}{path}"/>'
                for lang, sub in (("ru", ""), ("en", "en/"))
            )
            return loc[0] + "".join(links)

        sitemap.write_text(re.sub(r"<loc>(.*?)</loc>", twins, text), encoding="utf-8")


def main() -> None:
    if found := list(differences()):
        sys.exit("\n".join(found))
    if "--check" not in sys.argv[1:]:
        build()


if __name__ == "__main__":
    main()
