"""The proxy for Telegram on a server: telemt in its own container, next to the VPN and apart from it.

telemt speaks MTProto inside what looks like TLS to a real site; a stranger who opens the port is passed on to that
site. Its settings are one file the hub writes whole: the server has nothing the hub does not know, and a changed
file cuts off only the people who are gone from it.
"""

from __future__ import annotations

import asyncio
import hashlib
import json
import re
from collections.abc import Awaitable, Callable, Collection, Mapping
from dataclasses import dataclass, field
from typing import Any

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import errors, script_runner, templates
from vpnhub.infra.provisioning.ssh import SshClient, SshError

VERSION = "3.5.17"  # the same as in scripts/telegram/Dockerfile
CONTAINER = pc.TELEGRAM_CONTAINER
DEFAULT_SITE = "www.bing.com"
# 443 is where TLS is expected; the others are alternative HTTPS ports of large networks
PORTS = (443, 2053, 2083, 2096)

_SPEC = pc.ProtoSpec(
    id="telegram",
    label="Telegram",
    vendor="telegram",
    kind="telegram",
    container=CONTAINER,
    script_folder="telegram",
    proto_key="",
    default_port="443",
    transport="tcp",
)
_FOLDER = "/opt/vpnhub/telegram"
_API = "http://127.0.0.1:9091/v1"
_IDLE_USER = "idle"
_APPLY_SECONDS = 15
_TELEGRAM_SECONDS = 15

Step = Callable[[str], Awaitable[None]]


def config(site: str, idle_secret: str, secrets: Mapping[str, str]) -> str:
    """The whole settings file. secrets: link id → its secret. The same links give the same text."""
    people = "\n".join(f'"{name}" = "{secret}"' for name, secret in sorted(secrets.items()))
    return f"""\
[general]
use_middle_proxy = false
log_level = "silent"
beobachten = false
[general.modes]
classic = false
secure = false
tls = true
[general.links]
show = []
[network]
stun_use = false
http_ip_detect_urls = []
[server]
port = 8443
client_mss = "tspu"
client_mss_bulk = "1400"
[server.api]
enabled = true
listen = "127.0.0.1:9091"
whitelist = ["127.0.0.1/32"]
[[server.listeners]]
ip = "0.0.0.0"
[censorship]
tls_domain = "{site}"
mask = true
tls_emulation = true
tls_front_dir = "/data/front"
unknown_sni_action = "mask"
[access.user_enabled]
{_IDLE_USER} = false
[access.users]
{_IDLE_USER} = "{idle_secret}"
{people}
"""


def links(host: str, port: int, site: str, secret: str) -> dict[str, str]:
    """The link for Telegram itself and the one to send to somebody."""
    query = f"server={host}&port={port}&secret=ee{secret}{site.encode().hex()}"
    return {"tg": f"tg://proxy?{query}", "web": f"https://t.me/proxy?{query}"}


@dataclass(frozen=True)
class Status:
    running: bool
    applied: bool = False  # the program works by the settings asked about
    telegram_ok: bool | None = None  # the server reaches Telegram; None — not known
    version: str | None = None
    usage: dict[str, tuple[int, int]] = field(default_factory=dict)  # link id → (connections now, octets)


def busy_ports(listing: str) -> set[int]:
    """Ports from `ss -Hltn` and `docker ps --format '{{.Ports}}'`."""
    ports: set[int] = set()
    for line in listing.splitlines():
        words = line.split()
        if words and words[0] == "LISTEN" and len(words) > 3:
            ports.add(int(words[3].rpartition(":")[2]))
        for first, last in re.findall(r":(\d+)(?:-(\d+))?->[\d-]+/tcp", line):
            ports.update(range(int(first), int(last or first) + 1))
    return ports


async def _choose_port(ssh: SshClient, wanted: int | None, taken: Collection[int]) -> int:
    listing = await ssh.run(
        "sudo ss -Hltn 2>/dev/null; "
        f"sudo docker ps --format '{{{{.Names}}}} {{{{.Ports}}}}' | grep -v '^{CONTAINER} '; "
        f"sudo docker port {CONTAINER} 8443/tcp 2>/dev/null | sed 's/^/own /'"
    )
    own = {int(line.rpartition(":")[2]) for line in listing.stdout.splitlines() if line.startswith("own ")}
    busy = (busy_ports(listing.stdout) - own) | set(taken)
    port = next((p for p in ([wanted] if wanted else PORTS) if p not in busy), None)
    if port is None:
        raise errors.make("port_in_use", str(wanted) if wanted else "")
    return port


async def install(ssh: SshClient, port: int | None, taken: Collection[int], site: str, step: Step) -> int:
    """Everything up to an empty container on its port; returns the port. Repeating it starts from scratch."""
    try:
        await step("server")
        await script_runner.ready_host(ssh)
        port = await _choose_port(ssh, port, taken)
        variables = {
            "$CONTAINER_NAME": CONTAINER,
            "$DOCKERFILE_FOLDER": _FOLDER,
            "$TELEGRAM_PORT": str(port),
        }
        await step("image")
        await ssh.run(f'sudo mkdir -p {_FOLDER} && sudo chown "$(id -u)" {_FOLDER}')
        await script_runner._build_container(ssh, _SPEC, variables)
        await step("start")
        await ssh.run(f"sudo docker rm -fv {CONTAINER}")
        await ssh.run("sudo docker image prune -f --filter label=org.vpnhub.app=telegram")
        await script_runner._run_container(ssh, _SPEC, variables)
        await script_runner._setup_firewall(ssh, variables)
        await _check_site(ssh, site)
    except SshError as e:
        raise errors.make("ssh", str(e)) from e
    return port


async def _check_site(ssh: SshClient, site: str) -> None:
    """Without the site there is nothing to look like. An answer with an error code is an answer."""
    res = await ssh.run(f"sudo docker exec {CONTAINER} wget -q -T 10 -O /dev/null https://{site}/ 2>&1")
    if res.exit_status == 0 or "server returned error" in res.output:
        return
    await ssh.run(f"sudo docker rm -fv {CONTAINER}")
    if "No such container" in res.output or "is not running" in res.output:
        raise errors.make("container_missing")
    raise errors.make("telegram_site", site)


async def apply(ssh: SshClient, text: str) -> Status:
    """Make the server work by these settings and wait until the program confirms it."""
    status = await read(ssh, text)
    if status.running and not status.applied:
        # through stdin: the secrets are not on a command line and leave no temporary file on the server
        await ssh.run(
            f"sudo docker exec -i {CONTAINER} sh -c "
            "'umask 077; cat > /data/config.new && mv /data/config.new /data/config.toml'",
            stdin=text,
        )
        for _ in range(_APPLY_SECONDS):
            await asyncio.sleep(1)
            status = await read(ssh, text)
            if status.applied:
                break
        else:
            raise errors.make("telegram_not_applied")
    return status


async def wait_telegram(ssh: SshClient, text: str) -> Status:
    """After the start the first connections to Telegram take a few seconds."""
    status = await read(ssh, text)
    for _ in range(_TELEGRAM_SECONDS):
        if status.telegram_ok:
            break
        await asyncio.sleep(1)
        status = await read(ssh, text)
    return status


async def read(ssh: SshClient, text: str) -> Status:
    """What the program says about itself. The answer holds secrets and addresses of people: never log it."""
    res = await ssh.run(f"sudo docker inspect -f '{{{{.State.Running}}}}' {CONTAINER}")
    if res.exit_status != 0:
        if "no such" in res.output.lower():
            raise errors.make("container_missing")
        raise SshError("docker inspect failed")
    if res.stdout.strip() != "true":
        return Status(running=False)
    asks = ("config/state?sections=access", "users", "stats/upstreams", "system/info")
    ask = "; ".join(f'wget -q -T 3 -O - "{_API}/{path}"; echo' for path in asks)
    res = await ssh.run(f"sudo docker exec {CONTAINER} sh -c 'sha256sum < /data/config.toml; {ask}' 2>/dev/null")
    lines = res.stdout.split("\n")
    state, users, upstreams, info = (_data(line) for line in (*lines[1:5], "", "", "", "")[:4])
    same = lines[0].split(" ")[0] == hashlib.sha256(text.encode()).hexdigest()
    return Status(
        running=True,
        applied=same and isinstance(state, dict) and state["comparison"]["status"] == "published_match",
        telegram_ok=_telegram_ok(upstreams),
        version=info.get("version") if isinstance(info, dict) else None,
        usage={u["username"]: (u["current_connections"], u["total_octets"]) for u in users or []},
    )


def _data(line: str) -> Any:
    try:
        return json.loads(line).get("data")
    except (ValueError, AttributeError):
        return None


def _telegram_ok(upstreams: Any) -> bool | None:
    if not isinstance(upstreams, dict) or "upstreams" not in upstreams:
        return None
    return any(
        route["healthy"] and any(dc["latency_ema_ms"] is not None for dc in route["dc"])
        for route in upstreams["upstreams"]
    )


async def remove(ssh: SshClient) -> None:
    """The container, its image and its folder. An error means something is still there."""
    script = templates.replace_vars(templates.load_shared("remove_container.sh"), {"$CONTAINER_NAME": CONTAINER})
    await ssh.run_script(script)
    await ssh.run(f"sudo rm -rf {_FOLDER} && sudo rmdir --ignore-fail-on-non-empty $(dirname {_FOLDER})")
    left = await ssh.run("sudo docker ps -a --format '{{.Names}}'")
    if left.exit_status != 0 or CONTAINER in left.stdout.split():
        raise SshError("the container is still there")
