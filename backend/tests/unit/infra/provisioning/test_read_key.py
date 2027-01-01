"""The private key of a server, as people paste it."""

from __future__ import annotations

import asyncssh
import pytest

from vpnhub.infra.provisioning import ssh
from vpnhub.infra.provisioning.errors import localize
from vpnhub.infra.provisioning.ssh import SshError, read_key

pytestmark = pytest.mark.unit

KEY = asyncssh.generate_private_key("ssh-ed25519")


@pytest.mark.parametrize("form", ["openssh", "pkcs8-pem"])
@pytest.mark.parametrize(
    "pasted",
    [
        pytest.param(lambda text: text, id="whole"),
        pytest.param(lambda text: text.replace("\n", ""), id="a field of one line"),
        pytest.param(lambda text: text.replace("\n", " "), id="spaces"),
        pytest.param(lambda text: text.replace("\n", "\r\n"), id="windows"),
        pytest.param(lambda text: f"\n  {text.strip()}", id="space around"),
        pytest.param(lambda text: text.replace("\n", "\n    "), id="indented"),
    ],
)
def test_a_pasted_key_is_read(form, pasted):
    text = pasted(KEY.export_private_key(form).decode())
    assert read_key(text).export_public_key() == KEY.export_public_key()


def test_an_rsa_key_of_the_old_form_is_read_without_its_line_breaks():
    key = asyncssh.generate_private_key("ssh-rsa", key_size=2048)
    text = key.export_private_key("pkcs1-pem").decode().replace("\n", "")
    assert read_key(text).export_public_key() == key.export_public_key()


@pytest.mark.parametrize(
    ("text", "said"),
    [
        pytest.param(KEY.export_public_key().decode(), ssh.KEY_PUBLIC, id="public"),
        pytest.param(
            KEY.export_private_key("pkcs8-pem", passphrase="x").decode(), ssh.KEY_LOCKED, id="with a password"
        ),
        pytest.param("PuTTY-User-Key-File-3: ssh-ed25519\nEncryption: none", ssh.KEY_PUTTY, id="putty"),
        pytest.param("/home/me/.ssh/id_ed25519", ssh.KEY_WRONG, id="a path"),
        pytest.param("", ssh.KEY_WRONG, id="nothing"),
    ],
)
def test_what_is_no_key_says_what_to_do(text, said):
    with pytest.raises(SshError) as told:
        read_key(text)
    assert str(told.value) == said
    assert localize(said, "en") != said
