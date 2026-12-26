# Docker without Compose

Running VPN Hub directly with `docker run`. This suits you if you prefer to manage containers
by hand or want to take the stack apart step by step. For one server
[**Docker Compose**](compose.md) is almost always simpler; this page shows the same stack done "by hand".

## Requirements

- **Docker Engine 20.10+** (`docker version`).
- **`openssl`** to generate the secrets (`openssl rand -hex 32`).
- A free port **8000** on the host (or any other: map it on the outside).
- Everything else from [Requirements](requirements.md).

!!! info "There is no separate “just looking” mode"
    The panel always works with **PostgreSQL**. The migrations, the encryption of secrets and the
    backups are built for it, and the connection string is always converted to the `asyncpg` driver (an SQLite
    address in `DATABASE_URL` is not supported, and the container does not start with one). The fastest way to start both the
    database and the panel is one command with [**Docker Compose**](compose.md). Below is the same stack by hand with
    `docker run`, if you do not want to use Compose.

## Full setup (manual equivalent of `compose.yaml`)

These are the same images, volumes, variables and ports as in [`compose.yaml`](compose.md), only
split into separate commands. You need a network, a PostgreSQL container and an app container.

### 1. Prepare the secrets

Generate the **master key** and the **database password** (both hex, URL-safe) and save them:

```sh
export VPNHUB_MASTER_KEY=$(openssl rand -hex 32)
export POSTGRES_PASSWORD=$(openssl rand -hex 32)
```

!!! danger "Keep the master key away from the server"
    HKDF derives the encryption keys for the **SSH credentials of your servers** and the
    **backups** from `VPNHUB_MASTER_KEY`. **If you lose it, there is no way back**: you will not be able to decrypt the
    credentials or restore `.vhb` backups. Put the value in a password manager **before** you start. More in
    [Requirements → Master key](requirements.md#master-key).

### 2. Create a network

The app and the database talk to each other by container name, so they need a shared user-defined network:

```sh
docker network create vpnhub-net
```

### 3. Start PostgreSQL

Start **postgres:17** with a data volume and a healthcheck (`pg_isready`), so that you start the app
only when the database is ready:

```sh
docker run -d --name vpn-hub-db --network vpnhub-net \
  --restart unless-stopped \
  -e POSTGRES_USER=vpnhub \
  -e POSTGRES_DB=vpnhub \
  -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  -v vpnhub-pgdata:/var/lib/postgresql/data \
  --health-cmd="pg_isready -U vpnhub -d vpnhub" \
  --health-interval=10s --health-timeout=5s --health-retries=5 \
  postgres:17
```

Wait until the database becomes `healthy`:

```sh
docker inspect --format '{{.State.Health.Status}}' vpn-hub-db
```

It should print `healthy`. The database port is **not published** outside: it is reachable only inside the network.

### 4. Start the app

Start the panel's container in the same network. `DATABASE_URL` points to the database container by name,
`vpn-hub-db:5432`, and **the `asyncpg` driver is required**:

```sh
docker run -d --name vpn-hub --network vpnhub-net \
  --restart unless-stopped --pull=always \
  -p 127.0.0.1:8000:8000 \
  -e DATABASE_URL="postgresql+asyncpg://vpnhub:$POSTGRES_PASSWORD@vpn-hub-db:5432/vpnhub" \
  -e VPNHUB_MASTER_KEY="$VPNHUB_MASTER_KEY" \
  -e VPNHUB_BASE_URL="http://localhost:8000" \
  -e VPNHUB_BACKUP_DIR=/var/lib/vpnhub/backups \
  -e VPNHUB_PROVIDERS_FILE=/var/lib/vpnhub/data/providers.yaml \
  -v vpnhub-backups:/var/lib/vpnhub/backups \
  -v vpnhub-data:/var/lib/vpnhub/data \
  ghcr.io/alexeyshalaev/vpn-hub:latest
```

At startup the container runs the migrations itself (`alembic upgrade head`) and starts the panel on port 8000.

!!! info "Volumes keep your data"
    The three named volumes repeat `compose.yaml`: `vpnhub-pgdata` (PostgreSQL data),
    `vpnhub-backups` (`.vhb` database backups) and `vpnhub-data` (the provider catalog, which is edited in the panel and
    **written to disk**). Without them your edits and backups disappear when the container is recreated.

!!! warning "Do not change the port, map it on the outside"
    Inside the container the panel always listens on **8000** (the port comes from `PORT`, 8000 by default;
    `VPNHUB_PORT` is ignored, and the image's built-in `HEALTHCHECK` always calls `:8000/healthz`).
    To serve the panel on another host port, change the **left** part of `-p`, for example
    `-p 127.0.0.1:9000:8000`. Leave the right part (`:8000`) as it is.

!!! warning "Localhost only by default"
    `-p 127.0.0.1:8000:8000` publishes the panel **only on the host itself**. This is a safe default;
    to open it to the outside, use a [reverse proxy with HTTPS](reverse-proxy.md). To allow access by IP
    for a test or a LAN, replace it with `-p 0.0.0.0:8000:8000`. Do not expose the panel to the internet over HTTP.

### 5. Check that the stack is up

Look at the status of the containers:

```sh
docker ps
```

You should see both containers `Up` and the database `(healthy)`:

```text
CONTAINER ID   IMAGE                            STATUS                    PORTS                      NAMES
a1b2c3d4e5f6   ghcr.io/alexeyshalaev/vpn-hub…   Up 20 seconds             127.0.0.1:8000->8000/tcp   vpn-hub
f6e5d4c3b2a1   postgres:17                      Up 40 seconds (healthy)   5432/tcp                   vpn-hub-db
```

If something is wrong, look at the app's log: `docker logs -f vpn-hub`.

Open **`http://localhost:8000`** and you will see the **setup screen** (creating the first administrator). To
create the administrator right away, without the setup screen, add **both** variables to the command from step 4:
`-e VPNHUB_ADMIN_PHONE=+7… -e VPNHUB_ADMIN_PASSWORD=…` (the phone alone is not enough,
see [Environment variables](configuration.md)).

## Updating

To update, you `pull` the new image and recreate the app container; the volumes and the database stay.

!!! danger "Make a backup before updating"
    Download a fresh `.vhb` backup from the panel (or make sure there is one on the `vpnhub-backups` volume)
    **before** you update. Also check that you have saved `VPNHUB_MASTER_KEY`: without it a backup
    cannot be restored.

Pull the image, remove the old container and start a new one (the same `docker run` from step 4):

```sh
docker pull ghcr.io/alexeyshalaev/vpn-hub:latest
docker stop vpn-hub && docker rm vpn-hub
# then repeat the docker run command from step 4
```

Step-by-step instructions for every way of installing, including pinned versions, are in [Updating](updates.md).

## Management

Useful commands for this stack:

```sh
docker logs -f vpn-hub                       # panel logs
docker restart vpn-hub                        # restart
docker stop vpn-hub vpn-hub-db                # stop the stack
docker rm vpn-hub vpn-hub-db                  # remove the containers (the volumes are kept)
docker volume rm vpnhub-pgdata vpnhub-backups vpnhub-data   # delete the data (cannot be undone)
```

!!! tip "Compose is simpler"
    A manual `docker run` is wordy and easily drifts away from the reference setup. On one server the same stack
    starts with one command and updates with one command: see [**Docker Compose**](compose.md).

---

**Next:** [Docker Compose →](compose.md) · [Your own database →](external-db.md) ·
[HTTPS →](reverse-proxy.md) · [Updating →](updates.md)
