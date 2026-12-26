# External database

How to connect VPN Hub to **your own or a managed PostgreSQL** instead of the bundled one. The panel is one
container; with an external database its own Postgres container is not started, and the app only needs
`DATABASE_URL` pointing to the external host.

## When you need this

- You already have a **managed PostgreSQL**: AWS RDS / Aurora, Google Cloud SQL, Neon, Supabase,
  Yandex Managed PostgreSQL and so on. Then the provider takes care of backups, updates and high availability.
- Your company has a **shared or existing PostgreSQL**, and you do not need a second database.
- You want to keep the state **apart from the panel's host**, so that recreating or moving the container does not
  touch the data.

If none of this is about you, the bundled database is simpler: [Docker Compose](compose.md) or
[Kubernetes](kubernetes.md) with the bundled Postgres.

## Requirements

- **PostgreSQL 14+** reachable over the network (**17** is recommended, CI runs on it).
- A **database** and a **user** with full rights to it (see below). PostgreSQL extensions are **not
  needed**: the panel does not use them.
- A ready **`DATABASE_URL`** with the `asyncpg` driver (and usually TLS for a managed database).
- A **master key**: `openssl rand -hex 32` (see [Requirements → Master key](requirements.md#master-key)).
- Network access from the panel's host to the database port (usually `5432`). For a managed database, add the panel's
  IP to the allow-list / VPC.

## The DATABASE_URL format

```
postgresql+asyncpg://USER:PASSWORD@HOST:5432/DATABASE
```

- **The `asyncpg` driver is required**: exactly `postgresql+asyncpg://`, not `postgresql://` or
  `postgres://`.
- A managed database almost always needs TLS. Add the query parameter **`?ssl=require`** (or
  `?ssl=verify-full` with a CA check):

    ```
    postgresql+asyncpg://vpnhub:PASSWORD@db.example.com:5432/vpnhub?ssl=require
    ```

- **URL-encode special characters in the password**: `@` → `%40`, `:` → `%3A`, `/` → `%2F`. The easiest way is
  to generate a hex password (`openssl rand -hex 32`): it has no characters that need encoding.

!!! warning "A forgotten `?ssl=require` is the most common mistake at the first connection"
    Managed providers (RDS, Cloud SQL, Neon, Supabase) usually **require TLS** and reject
    unencrypted connections. Without `?ssl=require` the panel does not start, and the log shows an error
    connecting to the database. If the provider gives you a CA certificate and you want to verify it, use
    `?ssl=verify-full` (with the CA configured); otherwise `?ssl=require` is enough.

!!! info "An alias for the variable"
    Both names are accepted, `DATABASE_URL` and `VPNHUB_DATABASE_URL`; `DATABASE_URL` has priority.
    The full reference is in [Environment variables](configuration.md).

## What to prepare in the database

Create a database and a user, and give the user rights to it. An example for `psql` as the cluster
administrator:

```sql
CREATE ROLE vpnhub LOGIN PASSWORD 'GENERATED_PASSWORD';
CREATE DATABASE vpnhub OWNER vpnhub;
```

!!! info "Rights and extensions"
    It is enough for the user to be the **owner** of the database (or to have the right to create tables).
    The panel applies the schema itself with `alembic upgrade head` at startup. **CREATE EXTENSION is not
    required**: the panel uses no PostgreSQL extensions, so a restricted managed database
    without a superuser works too. With many providers the database and the user are already created in the web console;
    then just take their DSN.

## Installing with an external database

Below are the ways to install. In all of them the database is external, so there is no Postgres container/StatefulSet.

=== "Install script"

    The easiest way is the [script](scripts.md) with the `--external-db` flag:

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
      | bash -s -- --external-db 'postgresql+asyncpg://vpnhub:PA%40ss@db.example.com:5432/vpnhub?ssl=require'
    ```

    The script checks the DSN **before** the installation: it rewrites `postgres://`/`postgresql://` to
    the required `postgresql+asyncpg://`, reminds you about `?ssl=require` for a non-local host
    and escapes `$` for compose. It works together with `--domain` (HTTPS) and the other flags.

=== "Docker Compose"

    Download `compose.external-db.yaml` and the environment example, then copy it to `.env`:

    ```sh
    cp .env.external-db.example .env
    ```

    Open `.env` and fill in **`DATABASE_URL`** (your external host) and **`VPNHUB_MASTER_KEY`**.
    Generate a key if you do not have one yet:

    ```sh
    openssl rand -hex 32
    ```

    Start the stack, naming the file explicitly:

    ```sh
    docker compose -f compose.external-db.yaml up -d
    ```

    This compose file has no `postgres` service, only `app` and the volumes for backups
    (`/var/lib/vpnhub/backups`) and provider data (`/var/lib/vpnhub/data`). `DATABASE_URL` and
    `VPNHUB_MASTER_KEY` are required: without them compose stops with an error before the container starts.

    Check that the container is running and healthy:

    ```sh
    docker compose -f compose.external-db.yaml ps
    ```

    If all is well, you see one service, `app`, with the status `running`/`healthy`:

    ```
    NAME          IMAGE                                       STATUS                   PORTS
    vpnhub-app-1  ghcr.io/alexeyshalaev/vpn-hub:latest        Up 30 seconds (healthy)  127.0.0.1:8000->8000/tcp
    ```

=== "docker run"

    The same as the usual start in [Docker without Compose](docker.md), but **without** the Postgres container:
    `DATABASE_URL` points to the external host. Put in your own DSN and master key.
    Make the key with `openssl rand -hex 32` and save it right away:

    ```sh
    docker run -d --name vpn-hub --restart unless-stopped \
      -p 127.0.0.1:8000:8000 \
      -e DATABASE_URL='postgresql+asyncpg://vpnhub:PASSWORD@db.example.com:5432/vpnhub?ssl=require' \
      -e VPNHUB_MASTER_KEY='YOUR_MASTER_KEY' \
      -e VPNHUB_BASE_URL='http://localhost:8000' \
      -v vpnhub-backups:/var/lib/vpnhub/backups \
      -v vpnhub-data:/var/lib/vpnhub/data \
      ghcr.io/alexeyshalaev/vpn-hub:latest
    ```

    !!! warning "The container port is always 8000"
        The port inside is set by the `PORT` variable (`8000` by default), and the image's `HEALTHCHECK` always
        calls `:8000/healthz`. Do not change the port inside; publish it with `-p` (for example,
        `-p 127.0.0.1:9000:8000`). The variable `VPNHUB_PORT` **does not affect** the container.

    Check the status:

    ```sh
    docker ps --filter name=vpn-hub
    ```

    There should be one container, `vpn-hub`, with the status `Up … (healthy)`.

=== "Kubernetes"

    Use the **`external-db`** overlay: it takes `base/` **without** the Postgres StatefulSet.
    First create the namespace:

    ```sh
    kubectl apply -f base/namespace.yaml
    ```

    Copy the Secret template and fill it in:

    ```sh
    cp base/secret.example.yaml base/secret.yaml
    ```

    In `base/secret.yaml` set **`VPNHUB_MASTER_KEY`** and **`DATABASE_URL`** with the external host (with
    `?ssl=require` for a managed database). With an external database **`POSTGRES_PASSWORD` is not needed**: this variable
    belongs to the bundled Postgres, so you can delete it or leave it empty:

    ```yaml
    stringData:
      VPNHUB_MASTER_KEY: "<openssl rand -hex 32>"
      DATABASE_URL: "postgresql+asyncpg://vpnhub:PASSWORD@db.example.com:5432/vpnhub?ssl=require"
      # POSTGRES_PASSWORD is not used with an external database
    ```

    Apply the Secret, then the overlay:

    ```sh
    kubectl apply -f base/secret.yaml
    kubectl apply -k overlays/external-db
    ```

    The domain and the public address are set in `overlays/external-db/patch-ingress.yaml` (Ingress host + TLS) and
    `patch-config.yaml` (`VPNHUB_BASE_URL`), the image tag in `overlays/external-db/kustomization.yaml` (`images: newTag`).

    Check that the pod is up:

    ```sh
    kubectl -n vpnhub get pods
    ```

    Success is one `vpnhub` pod in the `Running` state, `READY 1/1`:

    ```
    NAME                      READY   STATUS    RESTARTS   AGE
    vpnhub-7d9c8b6f5c-abcde   1/1     Running   0          40s
    ```

    !!! warning "Keep the panel at one replica"
        The scheduler (backups, monitoring, sync) runs **in every replica** with no
        leader election, so with `replicas > 1` the background jobs are duplicated. Migrations are still safe
        (serialized with a transactional advisory lock).

## First sign-in

If you did **not** set `VPNHUB_ADMIN_PHONE` and `VPNHUB_ADMIN_PASSWORD`, the **setup screen** opens at the
first sign-in. You create the administrator there (and, if you did not set the master key in the environment, enter it too).
Set **both** administrator variables or neither.

!!! danger "The master key matters most"
    The keys that encrypt the **SSH credentials of your servers** and the
    **`.vhb` backups** are derived from `VPNHUB_MASTER_KEY`. **A lost key cannot be recovered**: without it you cannot decrypt
    the secrets or restore backups. Keep it in a password manager, **away** from both the server and the database. On an
    `https` address the panel **does not start** with a default or empty key.

## Backups and versions

- **The panel's `.vhb` backups** (a logical dump of rows) **do not depend on the PostgreSQL version**: you can
  restore them on another version of the database. They are on the volume `/var/lib/vpnhub/backups`.
- **Dumps of PostgreSQL itself** (`pg_dump`, snapshots, PITR) are up to your provider or you: with
  an external database the panel does not manage its backups.

!!! danger "Make a backup before updating"
    Before you change the image tag, make a `.vhb` backup of the panel (and/or a database dump at the provider).
    Migrations are applied automatically and are forward compatible, but a backup is a must-have
    safety net. The update steps for each way of installing are in [Updating](updates.md).

---

**Next:** [Docker Compose →](compose.md) · [Kubernetes →](kubernetes.md) ·
[Environment variables →](configuration.md)
