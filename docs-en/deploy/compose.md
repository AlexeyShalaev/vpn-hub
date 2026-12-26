# Docker Compose

**The recommended way** for one server (VPS): the panel and the bundled PostgreSQL 17 start
with a single `docker compose up -d` from ready-made files in the repository. Choose it if you have an ordinary
Linux server and know the basics of Docker.

## Requirements

- **Docker Engine** 20.10+ and the **Compose v2** plugin (the command is `docker compose`, not `docker-compose`).
  To check, run `docker compose version`.
- A **master key** and a database password: you will generate them with `openssl rand -hex 32` (see below).
- A domain and open ports 80/443 are **optional**. You need them only if you want HTTPS right away
  (see [HTTPS and domain](reverse-proxy.md)). They are not required for the first start.

The full list of platforms and resources is in [Requirements](requirements.md).

## 1. Get the files

You need three files from `deploy/compose/`: `compose.yaml`, `.env.example` and (for HTTPS)
`caddy.compose.yaml` with `Caddyfile`. Get them either way.

=== "Clone the repository"

    Clone the repository and go to the directory with the compose files.

    ```sh
    git clone https://github.com/AlexeyShalaev/vpn-hub.git
    cd vpn-hub/deploy/compose
    ```

=== "Download separate files"

    Create a working directory and download the files into it straight from GitHub.

    ```sh
    mkdir vpnhub && cd vpnhub
    curl -O https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/compose/compose.yaml
    curl -O https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/compose/.env.example
    ```

    For HTTPS, also download the Caddy overlay and its config.

    ```sh
    curl -O https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/compose/caddy.compose.yaml
    curl -O https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/compose/Caddyfile
    ```

## 2. Fill in `.env`

Copy the environment template to a working `.env`.

```sh
cp .env.example .env
```

Generate two secrets, one for the **master key** and one for the **PostgreSQL password**, and write them
to `.env` (the values `VPNHUB_MASTER_KEY` and `POSTGRES_PASSWORD`).

```sh
openssl rand -hex 32     # for VPNHUB_MASTER_KEY
openssl rand -hex 32     # for POSTGRES_PASSWORD
```

Required and useful `.env` variables:

| Variable | What to set |
|---|---|
| `VPNHUB_MASTER_KEY` | The recovery master key (`openssl rand -hex 32`). **Required.** |
| `POSTGRES_PASSWORD` | The password of the bundled PostgreSQL, also hex (URL-safe). **Required.** |
| `VPNHUB_BASE_URL` | The public address of the panel. `http://localhost:8000` by default; in production, `https://your.domain`. |
| `VPNHUB_HTTP_ADDR` | Where to publish the port on the host. `127.0.0.1:8000` by default (localhost only). |
| `VPNHUB_TAG` | The image tag: `latest` or a pinned version (`1.2.3` / `1.2`). Pinning is recommended in production. |
| `VPNHUB_ADMIN_PHONE`, `VPNHUB_ADMIN_PASSWORD` | Optional. If **both** are set, the administrator is created at startup; otherwise you get the setup screen. |

!!! danger "Keep the master key in a separate place"
    The keys that encrypt the **SSH credentials of your servers** and your **backups** are derived from
    `VPNHUB_MASTER_KEY`. **If you lose the key, you lose access to the secrets and cannot restore
    backups.** Keep it in a password manager, away from the server. On `https` the panel **will not start**
    with an empty or default key. More in [Requirements → Master key](requirements.md#master-key).

!!! warning "The default port is localhost only"
    `VPNHUB_HTTP_ADDR` is `127.0.0.1:8000` by default: the panel is reachable only from the host itself, and the
    port is **not** exposed outside. This protection is deliberate. To publish the panel on a domain, use a
    [reverse proxy](reverse-proxy.md). For access by IP without a proxy (test/LAN), set
    `VPNHUB_HTTP_ADDR=0.0.0.0:8000`.

## 3. Start the stack

Start both services in the background.

```sh
docker compose up -d
```

Check that the containers are up: the database is `healthy` and the app is `Up`.

```sh
docker compose ps
```

The output should look something like this:

```text
NAME          IMAGE                                  STATUS                    PORTS
vpnhub-app-1  ghcr.io/alexeyshalaev/vpn-hub:latest   Up 30 seconds             127.0.0.1:8000->8000/tcp
vpnhub-db-1   postgres:17                            Up 40 seconds (healthy)
```

The app starts only after the database becomes `healthy` (`depends_on: service_healthy`).
The first start runs the migrations (`alembic upgrade head`), which takes a few seconds.

!!! info "Startup order and migrations"
    Migrations at startup are serialized with a transactional advisory lock, so it is safe to start several
    instances in parallel. But the background scheduler (backups/monitoring/sync) runs **in every
    replica** with no leader election, so keep the app at **one replica** in Compose.

## 4. First sign-in

Open the panel in a browser at the address from `VPNHUB_BASE_URL` (`http://localhost:8000` by default).

- If you set **both** `VPNHUB_ADMIN_PHONE` and `VPNHUB_ADMIN_PASSWORD`, sign in with them.
- Otherwise the **setup screen** opens. There you create the first administrator (and, if you did not set
  `VPNHUB_MASTER_KEY`, enter the master key too).

After that you install the VPN software on your servers from inside the panel:
[Installing a VPN on a server](../owner/vpn.md).

## Managing the stack

| Command | What it does |
|---|---|
| `docker compose ps` | Status of the services. |
| `docker compose logs -f app` | Live log of the app (migrations, scheduler, errors). |
| `docker compose up -d` | Apply changes in `.env`/`compose.yaml` (recreates what has changed). |
| `docker compose down` | Stop and remove the containers. **The volumes are kept.** |
| `docker compose down -v` | The same, but **the volumes are deleted**: the database and the backups are gone. |

!!! danger "`down -v` destroys the data"
    `docker compose down` without `-v` stops the containers but **keeps** the volumes (`pgdata`,
    `backups`, `data`), so after `up -d` everything is in place. The `-v` flag deletes the volumes together with
    the database and the backups. Do not use `-v` if you do not want to lose your data.

## What is persistent

The stack uses the bundled **PostgreSQL 17** and three named volumes, so no data is lost when the containers
are recreated:

| Volume | Mount point | Contents |
|---|---|---|
| `pgdata` | `/var/lib/postgresql/data` | PostgreSQL data. |
| `backups` | `/var/lib/vpnhub/backups` | `.vhb` database backups. |
| `data` | `/var/lib/vpnhub/data` | The provider catalog (`providers.yaml`, edited in the panel). |

The PostgreSQL port is **not** published outside. Only the app can reach the database, over the internal
Compose network (`db:5432`).

## Variations

- **Your own or managed PostgreSQL** (RDS, Cloud SQL, Neon): do not start a second database, connect to
  yours. See [External database](external-db.md).
- **HTTPS on a domain**: add the Caddy overlay (automatic Let's Encrypt certificate). Download
  `caddy.compose.yaml` and `Caddyfile`, add three lines to `.env` (the domain gets into the
  `Caddyfile` by itself, no need to edit files), open 80/443 and restart the stack:

    ```sh title=".env"
    COMPOSE_FILE=compose.yaml:caddy.compose.yaml
    VPNHUB_DOMAIN=your.domain
    VPNHUB_BASE_URL=https://your.domain
    ```

    ```sh
    docker compose up -d
    ```

    The `COMPOSE_FILE` line ties the overlay to the stack: you do not need a double `-f`, and updates
    do not lose it. More in [HTTPS and domain](reverse-proxy.md).

- **Updating** to a new image version: see [Updating](updates.md).
- **All environment variables**: see the [Environment variables](configuration.md) reference.

---

**Next:** [HTTPS and domain →](reverse-proxy.md) · [Updating →](updates.md)
