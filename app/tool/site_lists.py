#!/usr/bin/env python3
"""Makes core/lists/ru.txt, blocked.txt and networks.txt anew, see core/lists/README.md. Needs only Python 3.9."""

import gzip
import json
import pathlib
import urllib.request

LISTS = pathlib.Path(__file__).parent.parent / "core" / "lists"
META = "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta"
BLOCKED = "https://raw.githubusercontent.com/1andrevich/Re-filter-lists/main"
COMMUNITY = "https://github.com/runetfreedom/russia-blocked-geosite/releases/latest/download/antifilter-download-community.txt"
VISITED = "https://raw.githubusercontent.com/zakird/crux-top-lists/main/data"

# Russian names whatever stands before them. The last two are ordinary domains that sell names inside.
ZONES = ["ru", "su", "xn--p1ai", "xn--p1acf", "moscow", "xn--80adxhks", "tatar", "xn--d1acj3b", "xn--80asehdb", "xn--80aswg", "xn--c1avg",
         "ru.com", "ru.net"]

# Russian companies and media that the source does not have.
MORE = """
1cfresh.com moedelo.org robokassa.com payler.com list-org.com rostender.info bidzaar.com yougile.com pachca.com moyklass.com
unisender.com sipuni.com ivideon.com topvisor.com advantshop.net salebot.pro
alfa.bank alfabank.mobi vtb.promo vtb.tips sberbusiness.live sbercrm.com sberlabs.com sbermarket.tech fincult.info
magnit.help ozon.uz sunlight.net kari.com zolla.com oodji.com 12storeez.com lichi.com mi-shop.com store77.net megastroy.com
kerama-marazzi.com lazurit.com shatura.com faberlic.com siberianhealth.com tk-kit.net
youdo.com youtravel.me level.travel sputnik8.com infoflot.com vodohod.com azimuthotels.com 101hotels.com fstravel.com tutu.travel
avtovokzal.org unitiki.com autobustime.com rzd.plus rzd.media rzdtour.com
flyredwings.com flysmartavia.com rossiya-airlines.com krr.aero kazan.aero khv.aero aer.aero
kudago.com ticketscloud.com ticketscloud.org qtickets.events hermitagemuseum.org kremlinpalace.org docdoc.tel
stepik.org sirius.online puzzle-english.com pruffme.com onlinetestpad.com ismart.org eschool.center videouroki.net modeus.org
arzamas.academy lizaalert.org championat.com sport-express.net spartak.com vtb-league.com
tsargrad.tv ren.tv mir24.tv ntvplus.tv vokrug.tv limehd.tv kp.media ura.news vgudok.com russianfood.com kinoafisha.info
""".split()

# In the source, but not Russian: a Ukrainian host and a Swiss bank.
WRONG = ["at.ua", "ucoz.ua", "ubs.com"]

# VKontakte with Odnoklassniki, Mail and MAX, and Yandex. Their calls go to bare addresses.
NETWORKS = [47541, 47542, 47764, 28709, 13238]

# Where Google counts what people open: Russia, and the countries that people with a VPN seem to be in.
COUNTRIES = "ru by kz kg uz am ge de nl fi lv ee pl rs tr".split()


def load(url: str) -> bytes:
    with urllib.request.urlopen(url, timeout=120) as answer:
        return answer.read()


def lines(url: str) -> "list[str]":
    return load(url).decode().split()


def zone(name: str, names: "set[str]") -> "str | None":
    """The longest of the names that has this one inside."""
    parts = name.split(".")
    return next((z for i in range(len(parts)) if (z := ".".join(parts[i:])) in names), None)


def without_inner(names: "set[str]") -> "list[str]":
    return sorted(n for n in names if "." not in n or not zone(n.split(".", 1)[1], names))


def visited() -> "set[str]":
    month = max(f["name"] for f in json.loads(load("https://api.github.com/repos/zakird/crux-top-lists/contents/data/country/ru")))
    hosts = set()
    for country in COUNTRIES:
        for row in gzip.decompress(load(f"{VISITED}/country/{country}/{month}")).decode().split()[1:]:
            hosts.add(row.split("://")[-1].rsplit(",", 1)[0].split(":")[0])
    return hosts


def main() -> None:
    source = {n.removeprefix("+.") for n in lines(f"{META}/geo/geosite/category-ru.list")}
    russian = (source | set(ZONES) | set(MORE)) - set(WRONG)
    (LISTS / "ru.txt").write_text("".join(f"+.{n}\n" for n in without_inner(russian)))

    # A name of the source itself is a service that works in Russia, also when a list of blocked sites has it.
    hosts = set(ZONES) | {n for n in russian if n.startswith("ucoz.")}
    known = lines(f"{BLOCKED}/domains_all.lst")
    refused = {n.removeprefix("www.") for n in known if zone(n, russian) in hosts}
    community = lines(f"{BLOCKED}/community.lst") + lines(COMMUNITY)
    chosen = {n.removeprefix("www.") for n in community if zone(n, russian) in hosts}
    chosen |= {z for host in visited() if (z := zone(host, refused))}
    (LISTS / "blocked.txt").write_text("".join(f"+.{n}\n" for n in without_inner(chosen)))

    networks = {n for number in NETWORKS for n in lines(f"{META}/asn/AS{number}.list") if ":" not in n}
    (LISTS / "networks.txt").write_text("".join(f"{n}\n" for n in sorted(networks, key=lambda n: [int(p) for p in n.split("/")[0].split(".")])))


if __name__ == "__main__":
    main()
