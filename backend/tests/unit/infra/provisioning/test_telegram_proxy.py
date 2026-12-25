"""The proxy for Telegram on a server: its settings, the choice of a port, what the program tells about itself."""

from __future__ import annotations

import hashlib
import json
import tomllib

import pytest

from vpnhub.infra.provisioning import constants as pc
from vpnhub.infra.provisioning import telegram_proxy as node
from vpnhub.infra.provisioning import templates
from vpnhub.infra.provisioning.errors import ProvisioningError
from vpnhub.infra.provisioning.script_runner import _check_docker_run_output
from vpnhub.infra.provisioning.ssh import SshError, SshResult

pytestmark = pytest.mark.unit

SECRET = "0123456789abcdef0123456789abcdef"


class Ssh:
    """Answers by a part of the command."""

    def __init__(self, **answers: SshResult | str) -> None:
        self.answers = answers
        self.sent: list[tuple[str, str | None]] = []

    async def run(self, command: str, *, stdin: str | None = None) -> SshResult:
        self.sent.append((command, stdin))
        for part, answer in self.answers.items():
            if part.replace("_", " ") in command:
                return SshResult(answer, "", 0) if isinstance(answer, str) else answer
        return SshResult("", "", 0)

    run_script = run


def test__it_is_not_a_vpn() -> None:
    assert node.CONTAINER not in {spec.container for spec in pc.PROTOCOLS.values()}
    assert "telegram" not in pc.PROTOCOLS
    assert "telegram" not in pc.VENDOR_PROTOS


def test__dockerfile__takes_the_version_the_hub_expects_and_checks_it() -> None:
    dockerfile = templates.load_protocol("telegram", "Dockerfile")
    assert f'TELEMT_VERSION="{node.VERSION}"' in dockerfile
    assert dockerfile.count(") sum=") == 2
    assert "sha256sum -c" in dockerfile


def test__config__is_the_same_for_the_same_links_and_has_no_sponsor() -> None:
    text = node.config("www.bing.com", "f" * 32, {"b": SECRET, "a": "1" * 32})
    assert text == node.config("www.bing.com", "f" * 32, {"a": "1" * 32, "b": SECRET})
    settings = tomllib.loads(text)
    assert settings["access"]["users"] == {"idle": "f" * 32, "a": "1" * 32, "b": SECRET}
    assert settings["access"]["user_enabled"] == {"idle": False}
    assert settings["general"]["modes"] == {"classic": False, "secure": False, "tls": True}
    assert settings["general"]["use_middle_proxy"] is False  # the way to Telegram a sponsor channel needs
    assert "ad_tag" not in text
    assert settings["server"]["api"]["listen"].startswith("127.0.0.1:")
    assert settings["general"]["links"]["show"] == []


def test__links__carry_the_secret_with_the_name_of_the_site() -> None:
    links = node.links("203.0.113.10", 443, "a.example", SECRET)
    query = f"server=203.0.113.10&port=443&secret=ee{SECRET}{b'a.example'.hex()}"
    assert links == {"tg": f"tg://proxy?{query}", "web": f"https://t.me/proxy?{query}"}


LISTING = """\
LISTEN 0      4096         0.0.0.0:22         0.0.0.0:*
LISTEN 0      4096            [::]:443           [::]:*
LISTEN 0      4096         0.0.0.0:2053       0.0.0.0:*
amnezia-awg2 0.0.0.0:51820->51820/udp, :::51820->51820/udp
web 0.0.0.0:8000-8002->8000-8002/tcp
"""


def test__busy_ports() -> None:
    assert node.busy_ports(LISTING) == {22, 443, 2053, 8000, 8001, 8002}


@pytest.mark.parametrize(
    ("wanted", "taken", "own", "port"),
    [
        (None, (), "", 2083),  # 443 and 2053 are busy
        (None, (2083,), "", 2096),  # a stopped VPN holds its port too
        (2053, (), "own 0.0.0.0:2053\n", 2053),  # busy by the proxy itself
        (9000, (), "", 9000),
    ],
)
async def test__choose_port(wanted, taken, own, port) -> None:
    assert await node._choose_port(Ssh(ss=LISTING + own), wanted, taken) == port


async def test__choose_port__a_busy_one_is_refused() -> None:
    with pytest.raises(ProvisioningError) as e:
        await node._choose_port(Ssh(ss=LISTING), 443, ())
    assert e.value.code == "port_in_use"
    assert "443" in e.value.message


def test__docker_says_that_the_port_is_allocated() -> None:
    with pytest.raises(ProvisioningError) as e:
        _check_docker_run_output("Bind for 0.0.0.0:443 failed: port is already allocated.")
    assert e.value.code == "port_in_use"


def _api(text: str, state: str = "published_match", latency: float | None = 3.0) -> str:
    answers = [
        {"comparison": {"status": state}},
        [{"username": "a", "current_connections": 1, "total_octets": 5, "active_unique_ips_list": ["198.51.100.1"]}],
        {"upstreams": [{"healthy": True, "dc": [{"dc": 1, "latency_ema_ms": latency}]}]},
        {"version": "3.5.17"},
    ]
    lines = [f"{hashlib.sha256(text.encode()).hexdigest()}  -", *(json.dumps({"data": a}) for a in answers)]
    return "\n".join(lines) + "\n"


async def test__read__a_working_proxy() -> None:
    status = await node.read(Ssh(inspect="true\n", exec=_api("text")), "text")
    assert status == node.Status(True, True, True, "3.5.17", {"a": (1, 5)})


async def test__read__other_settings_or_no_telegram() -> None:
    assert not (await node.read(Ssh(inspect="true\n", exec=_api("old")), "text")).applied
    assert not (await node.read(Ssh(inspect="true\n", exec=_api("text", "pending")), "text")).applied
    assert (await node.read(Ssh(inspect="true\n", exec=_api("text", latency=None)), "text")).telegram_ok is False
    silent = await node.read(Ssh(inspect="true\n", exec="0  -\n\n"), "text")
    assert (silent.running, silent.applied, silent.telegram_ok, silent.usage) == (True, False, None, {})


async def test__read__no_container_is_not_the_same_as_no_answer() -> None:
    with pytest.raises(ProvisioningError) as e:
        await node.read(Ssh(inspect=SshResult("", "Error: No such object: vpnhub-telegram", 1)), "text")
    assert e.value.code == "container_missing"
    with pytest.raises(SshError):
        await node.read(Ssh(inspect=SshResult("", "Cannot connect to the Docker daemon", 1)), "text")
    assert not (await node.read(Ssh(inspect="false\n"), "text")).running


async def test__apply__secrets_go_through_stdin_only() -> None:
    text = node.config("www.bing.com", "f" * 32, {"a": SECRET})

    class Server(Ssh):
        have = ""

        async def run(self, command, *, stdin=None):
            if stdin is not None:
                self.have = stdin
            self.answers["exec"] = _api(self.have)
            return await super().run(command, stdin=stdin)

    ssh = Server(inspect="true\n")
    assert (await node.apply(ssh, text)).applied
    assert [stdin for _, stdin in ssh.sent if stdin] == [text]
    assert not any(SECRET in command for command, _ in ssh.sent)
    ssh.sent.clear()
    await node.apply(ssh, text)
    assert not any(stdin for _, stdin in ssh.sent)  # nothing to change


async def test__remove__a_container_that_stayed_is_an_error() -> None:
    await node.remove(Ssh(ps="amnezia-xray\n"))
    with pytest.raises(SshError):
        await node.remove(Ssh(ps="amnezia-xray\nvpnhub-telegram\n"))
