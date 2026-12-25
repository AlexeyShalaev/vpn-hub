"""The proxy for Telegram from the button to the removal, on a container that plays a server.

Runs the real services of Hub against it and talks to Telegram through the proxy up to the answer of a data centre;
no account is needed. DATABASE_URL points to an empty PostgreSQL database after `alembic upgrade head`.

  docker build -t tgtrial-server tools/telegram-proxy
  docker run -d --name tgtrial-server --privileged --cgroupns=private --tmpfs /run --tmpfs /tmp \
    -p 127.0.0.1:22022:22 -p 127.0.0.1:2053:2053 -p 127.0.0.1:2083:2083 tgtrial-server
  python tools/telegram-proxy/trial.py
  docker rm -fv tgtrial-server; docker rmi tgtrial-server
"""

import asyncio
import contextlib
import io
import subprocess
import sys
import time
from urllib.parse import parse_qs, urlparse

from client import Refused, Telegram
from sqlalchemy import update
from sqlalchemy.ext.asyncio import async_sessionmaker, create_async_engine

from vpnhub.api.config import Settings
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.uow import build_uow
from vpnhub.services import telegram_proxy
from vpnhub.services.admin import AdminService
from vpnhub.services.backups import BackupService
from vpnhub.services.groups import GroupService
from vpnhub.services.pools import PoolService
from vpnhub.services.servers import ServerService
from vpnhub.services.telegram_proxy import TelegramProxyService

HOST, SSH_PORT, BOX = "127.0.0.1", "22022", "tgtrial-server"
TELEGRAM_NETS = ("149.154.160.0/20", "91.108.0.0/16", "91.105.192.0/23", "185.76.151.0/24")
failed: list[str] = []


class Tee(io.TextIOBase):
    """What Hub printed: its log must hold no link."""

    def __init__(self, out: io.TextIOBase) -> None:
        self.out, self.seen = out, ""

    def write(self, text: str) -> int:
        self.seen += text
        return self.out.write(text)

    def flush(self) -> None:
        self.out.flush()


def check(what: str, ok: object, note: object = "") -> None:
    print(f"{'ok  ' if ok else 'FAIL'} {what}" + (f": {note}" if note != "" else ""), flush=True)
    if not ok:
        failed.append(what)


def on_server(command: str) -> str:
    return subprocess.run(["docker", "exec", BOX, "sh", "-c", command], capture_output=True, text=True).stdout.strip()


def client(link: dict) -> Telegram:
    query = {k: v[0] for k, v in parse_qs(urlparse(link["tg"]).query).items()}
    return Telegram(query["server"], int(query["port"]), query["secret"])


async def answer(link: dict) -> str:
    """What a new connection through this link gets."""
    try:
        async with client(link) as telegram:
            return await telegram.ask()
    except (Refused, OSError) as e:
        return f"refused: {e}"


def stranger(port: int, site: str) -> str:
    """A browser that opens the port: the site itself with its own certificate."""
    curl = ["curl", "-sS", "-o", "/dev/null", "-w", "%{http_code} %{ssl_verify_result}", "--max-time", "15"]
    run = subprocess.run(
        [*curl, "--resolve", f"{site}:{port}:{HOST}", f"https://{site}:{port}/"], capture_output=True, text=True
    )
    return run.stdout + run.stderr


async def main() -> None:
    settings = Settings(monitor_timeout=5.0)
    settings.secret_key = "trial"
    engine = create_async_engine(settings.database_url)
    uow = build_uow(async_sessionmaker(engine, expire_on_commit=False))
    servers, telegram, groups, pools = (
        cls(uow, settings) for cls in (ServerService, TelegramProxyService, GroupService, PoolService)
    )
    admin = AdminService(uow, settings, BackupService(uow, settings))
    async with uow.transaction() as tx:
        people = [
            m.User(phone=f"+7000{time.time_ns() % 10**6:06}{n}", name=name, password_hash="-", status="active")
            for n, name in enumerate(("Owner", "Anna", "Boris"))
        ]
        tx.session.add_all(people)
    owner, anna, boris = (p.id for p in people)
    sid = (
        await servers.create(
            owner,
            {
                "name": "Trial",
                "ip": HOST,
                "location": "Here",
                "sshPort": SSH_PORT,
                "auth": "password",
                "secret": "trial",
            },
        )
    )["id"]
    pool = await pools.create(owner, "Pool", [sid])
    group = await groups.create(owner, "Owner", "Friends")
    async with uow.transaction() as tx:
        members = [m.GroupMember(group_id=group["id"], user_id=uid, display_name="-") for uid in (anna, boris)]
        tx.session.add_all(members)
    await groups.toggle_pool(owner, group["id"], pool["id"])

    async def install(port: int | None = None, site: str | None = None) -> dict:
        started, steps = time.monotonic(), []
        view = await telegram.install(owner, sid, port, site, confirmed=True)
        while view["state"] == "installing":
            if view["step"] not in steps:
                steps.append(view["step"])
            await asyncio.sleep(0.3)
            view = await telegram.get(owner, sid)
        shown = {
            k: view[k] for k in ("state", "errorCode", "port", "version", "running", "telegramOk", "portOk", "pending")
        }
        print(f"     {time.monotonic() - started:.0f} s, steps {steps}: {shown}", flush=True)
        return view

    print("== installation; 443 is taken by something the hub does not know")
    on_server("docker run -d --name busy -p 443:80 alpine:3.22 sleep 9999")
    view = await install()
    check(
        "installed on the next port",
        view["state"] == "installed" and view["port"] == 2053,
        view["error"] or view["port"],
    )
    check("the server reaches Telegram", view["telegramOk"])
    check("the port opens from outside", view["portOk"])
    check("nobody has a link yet", not any(p["link"] for p in view["people"]))

    print("== people")
    links = {
        name: await telegram.connect(uid, sid) for name, uid in (("owner", owner), ("anna", anna), ("boris", boris))
    }
    check("the server confirmed every link", all(link["ready"] for link in links.values()))
    for name, link in links.items():
        check(f"{name}: a data centre answers", (got := await answer(link)) == "resPQ", got)
    key = parse_qs(urlparse(links["anna"]["tg"]).query)["secret"][0][2:34]
    broken = {"tg": links["anna"]["tg"].replace(key, "0" * 32)}
    check("a foreign secret is refused", (got := await answer(broken)) != "resPQ", got)
    check("a stranger gets the real site", (got := stranger(2053, "www.bing.com")).endswith(" 0"), got)
    await telegram.refresh(sid)
    view = await telegram.get(owner, sid)
    check("last use is known", all(p["lastSeenAt"] for p in view["people"]))

    print("== the same installation once more")
    view = await install()
    check("the port is the same", view["port"] == 2053)
    check("the links live on", all([await answer(link) == "resPQ" for link in links.values()]))
    view = await install(port=443)
    check("a taken port is refused by name", view["errorCode"] == "port_in_use", view["error"])
    check("and the proxy goes on working", await answer(links["anna"]) == "resPQ")
    await telegram.refresh(sid)
    check("the next sync says so", (await telegram.get(owner, sid))["state"] == "installed")

    print("== Boris leaves the group while connected")
    async with client(links["anna"]) as a, client(links["boris"]) as b, client(links["owner"]) as o:
        await asyncio.gather(a.ask(), b.ask(), o.ask())
        started = time.monotonic()
        result = await groups.remove_member(owner, group["id"], members[1].id)
        check("the revoke is confirmed", not result["revokeFailed"], f"{time.monotonic() - started:.1f} s")
        rest = await b.reader.read(1)
        check("his connection is cut", rest == b"")
        check("the others did not notice", await a.ask() == "resPQ" and await o.ask() == "resPQ")
    check("his link is dead", (got := await answer(links["boris"])) != "resPQ", got)

    print("== a new link, a blocked person")
    await telegram.renew(owner, sid, anna)
    check("the old link is dead", await answer(links["anna"]) != "resPQ")
    check("the person sees that", (await telegram.mine(anna))[0]["link"] == "outdated")
    links["anna"] = await telegram.connect(anna, sid)
    check("the new one works", await answer(links["anna"]) == "resPQ")
    await admin.update_user(anna, "Anna", people[1].phone, "blocked", None)
    check("a blocked person is out", await answer(links["anna"]) != "resPQ")
    check("the owner stays", await answer(links["owner"]) == "resPQ")

    print("== the server restarts without the hub")
    subprocess.run(["docker", "restart", BOX], capture_output=True, check=True)
    started = time.monotonic()
    while (got := await answer(links["owner"])) != "resPQ" and time.monotonic() - started < 90:
        await asyncio.sleep(1)
    check("the link works again", got == "resPQ", f"{time.monotonic() - started:.0f} s")

    print("== the hub stops in the middle of an installation")
    await telegram.install(owner, sid, None, None, confirmed=True)
    await asyncio.sleep(4)
    for task in list(telegram_proxy._tasks):
        task.cancel()
    await asyncio.sleep(1)
    check("it is left as going on", (await telegram.get(owner, sid))["state"] == "installing")
    async with uow.transaction() as tx:  # the next sync, but the server does not answer
        await tx.session.execute(update(m.Server).values(ssh_port="1"))
    await telegram.refresh(sid)
    check("the next sync says it broke", (await telegram.get(owner, sid))["errorCode"] == "telegram_interrupted")
    async with uow.transaction() as tx:
        await tx.session.execute(update(m.Server).values(ssh_port=SSH_PORT))
    check("and it can be repeated", (await install())["state"] == "installed")

    print("== mistakes and bad luck")
    view = await install(site="no-such-site.invalid")
    check("a site that does not open is named", view["errorCode"] == "telegram_site", view["error"])
    check("and the proxy goes on working", await answer(links["owner"]) == "resPQ")
    view = await install(port=2083, site="www.microsoft.com")
    check("another port and site", (view["state"], view["port"]) == ("installed", 2083), view["error"] or "")
    check("the old link is marked", (await telegram.mine(owner))[0]["link"] == "outdated")
    links["owner"] = await telegram.connect(owner, sid)
    check("the new link works", (got := await answer(links["owner"])) == "resPQ", got)
    check("a stranger gets the other site", (got := stranger(2083, "www.microsoft.com")).endswith(" 0"), got)
    for net in TELEGRAM_NETS:
        on_server(f"iptables -I DOCKER-USER -d {net} -j DROP")
    view = await install()
    check("a server without Telegram is told", view["state"] == "installed" and view["telegramOk"] is False)
    for net in TELEGRAM_NETS:
        on_server(f"iptables -D DOCKER-USER -d {net} -j DROP")

    print("== removal")
    await telegram.remove(owner, sid)
    left = on_server(
        "docker ps -a --format '{{.Names}}' | grep -v busy; docker images -q --filter label=org.vpnhub.app=telegram; "
        "ls -d /opt/vpnhub 2>/dev/null; ss -Hltn | grep -E ':(2053|2083) '"
    )
    check("nothing is left on the server", left == "", left)
    check(
        "nothing is left in the hub",
        (await telegram.get(owner, sid))["state"] == "absent" and not await telegram.mine(owner),
    )
    async with uow.query() as tx:
        notes = [f"{e.type} {e.meta_json}" for e in await tx.audit.all()]
    keys = [parse_qs(urlparse(link["tg"]).query)["secret"][0][2:34] for link in links.values()]
    printed = sys.stdout.seen + sys.stderr.seen  # type: ignore[attr-defined]
    check("no secret in the log and in the audit", not any(k in printed or k in " ".join(notes) for k in keys))
    print("\n".join(notes))
    await engine.dispose()


sys.stdout, sys.stderr = Tee(sys.stdout), Tee(sys.stderr)  # type: ignore[assignment, arg-type]
with contextlib.suppress(KeyboardInterrupt):
    asyncio.run(main())
print("FAILED: " + ", ".join(failed) if failed else "all ok")
sys.exit(bool(failed))
