# Installation

Installing VPN Hub means starting **one Docker image**, `ghcr.io/alexeyshalaev/vpn-hub`
(linux/amd64 and arm64), next to **PostgreSQL**, which starts automatically. All you need is a
machine with **Docker** (Engine 20.10+ with Compose v2). It takes a couple of minutes.

No wish to deal with commands? [The VPN Hub app](app.md) puts the panel on your server by itself, together with a VPN. It can
also keep the panel [right on your computer](computer.md).

## Quick install

=== "One command (script)"

    The script checks Docker, generates the secrets, starts the panel with the bundled PostgreSQL
    and waits until it is ready. To try it on your own computer:

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
    ```

    On a VPS with a domain, you get HTTPS right away (Caddy and the Let's Encrypt certificate set themselves up):

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
      | bash -s -- --domain vpn.example.com     # ← put your own domain here
    ```

    No domain? `… | sudo bash -s -- --ip auto --install-docker` opens the panel at `https://IP:8443`
    with a real certificate ([more](scripts.md#ip)).

    For the other flags (external database, your own directory, Windows) and for the "download and read
    the script first" way, see [Install script](scripts.md).

=== "Docker Compose"

    Download the files, fill in two secrets and start the stack:

    ```sh
    git clone https://github.com/AlexeyShalaev/vpn-hub.git && cd vpn-hub/deploy/compose
    cp .env.example .env
    openssl rand -hex 32     # put it in .env as VPNHUB_MASTER_KEY
    openssl rand -hex 32     # put it in .env as POSTGRES_PASSWORD
    docker compose up -d
    ```

    Every step and how to manage the stack are explained in [Docker Compose](compose.md).

Done. Open **`http://localhost:8000`** and the panel will offer to create the first administrator:
[First start and sign-in](../guide/first-run.md).

!!! danger "Save the master key right away"
    `VPNHUB_MASTER_KEY` from `.env` encrypts the **SSH credentials of your servers** and your **backups**.
    **A lost key cannot be recovered**: without it you cannot decrypt the secrets or restore a backup.
    Copy it to a password manager, away from the server, right now.
    More in [Requirements → Master key](requirements.md#master-key).

!!! tip "This is not the VPN installation on your servers"
    Here you install **the panel itself**. The VPN software (Amnezia, OpenVPN, Outline) goes onto your rented
    servers later, over SSH, **from inside the panel**. See [Installing a VPN on a server](../owner/vpn.md).

## All ways to install

Every way gives the same result: a working panel at `http(s)://your-address`. The difference is
what you already have and what you find easier to manage.

| Way | When to choose it | Page |
|---|---|---|
| **From the app** | you only have the access to a server, no commands and no domain are needed | [From the app](app.md) |
| **On your own computer** | for you and a couple of relatives, with no panel on the internet | [On a computer](computer.md) |
| **Docker Compose** | the standard for one server (VPS), recommended for most people | [Docker Compose](compose.md) |
| **Install script** | "just set it up for me": the same Compose with one command | [Script](scripts.md) |
| **Docker without Compose** | you want to build the stack by hand with `docker run` | [Docker without Compose](docker.md) |
| **Kubernetes** | you already have a cluster | [Kubernetes](kubernetes.md) |

Before a production install, look through the [**Requirements**](requirements.md): platforms, ports, resources.

## After the installation

- **HTTPS on a domain**: see [HTTPS and domain](reverse-proxy.md). The ready-made Caddy overlay gets the
  certificate by itself, and there are examples for Traefik and nginx.
- **Your own PostgreSQL** (managed RDS / Cloud SQL / Neon or an existing one): there is no need for a second
  database, see [External database](external-db.md).
- **Updating to a new version**: see [Updating](updates.md).
- **All settings**: see the [Environment variables](configuration.md) reference.

## What's next

1. [First start and sign-in](../guide/first-run.md): the administrator, the master key, signing in.
2. [Quick start for the owner](../guide/quickstart.md): from an empty panel to a working VPN for your family and friends.
