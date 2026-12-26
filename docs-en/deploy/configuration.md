# Environment variables

The panel is configured through the environment. The only required variable is `DATABASE_URL`;
for a real deployment also add `VPNHUB_MASTER_KEY`. All the others start with `VPNHUB_` and
have sensible defaults.

!!! info "How to pass them"
    In **Compose**, through `.env` (see [Docker Compose](compose.md)). In **Kubernetes**, through a
    ConfigMap (non-secret) and a Secret (secret, see [Kubernetes](kubernetes.md)). In `docker run`,
    with the flags `-e` / `--env-file`.

## Security

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_MASTER_KEY` | — | **The recovery key.** HKDF derives the encryption keys for secrets and backups from it; it is the **only source** of the encryption key. Required on `https` (otherwise the panel does not start). See [Requirements → Master key](requirements.md#master-key). |
| `VPNHUB_BACKUP_KEY` | — | An explicit key for encrypting backups. If set, it takes priority over the key from the database, but **not** over the one derived from the master key. Usually not needed. |

## Database

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | — (**required**: the app does not start without it) | PostgreSQL DSN. **The `asyncpg` driver is required.** For a managed database add `?ssl=require`. |

!!! warning "The alias `DATABASE_URL` / `VPNHUB_DATABASE_URL`"
    Both names are accepted, but `DATABASE_URL` has priority. URL-encode special characters in the password
    (`@`→`%40`, `:`→`%3A`, `/`→`%2F`) or use a hex password (`openssl rand -hex 32`).

## Network and address

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_BASE_URL` | `http://localhost:8000` | The public address of the panel. On `https`, HSTS is turned on and **a valid master key is required**. It must match the domain in the reverse proxy / Ingress. The domain and origin for [passkeys](../help/profile.md#passkeys) are also taken from it: passkeys work only on an `https` domain (or `localhost`) and only at this address. |
| `VPNHUB_TRUSTED_PROXY` | `false` | The app is behind a reverse proxy. `true` → trust `X-Forwarded-Proto` (the `Secure` flag of the cookie on https) and `X-Forwarded-For` (the real client IP for the rate limit and audit; the rightmost element, added by the proxy, is used). The Caddy overlay and the k8s ConfigMap turn this on themselves. |
| `PORT` | `8000` | The port inside the container. |

!!! warning "Port: use `PORT`, not `VPNHUB_PORT`"
    In the official image the process is started by `entrypoint.sh`, which reads **only `PORT`**.
    The variable `VPNHUB_PORT` does not affect the container. Also, the image's built-in `HEALTHCHECK`
    always calls `:8000/healthz`, so if you change the port, the image's healthcheck stops working. In
    most deployments there is no need to change the port: map it on the outside (`-p 9000:8000` /
    `VPNHUB_HTTP_ADDR`) and leave 8000 inside.

## First administrator

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_ADMIN_PHONE` | — | Phone number of the first administrator. |
| `VPNHUB_ADMIN_PASSWORD` | — | Password of the first administrator. |

The administrator is created at startup only if **both** variables are set. If they are not, the setup screen
opens at the first sign-in.

!!! info "A detail about the setup screen"
    The setup screen is shown while there is no administrator in the database **and** `VPNHUB_ADMIN_PHONE` is not set.
    If you set only `VPNHUB_ADMIN_PHONE` without a password, the setup screen is hidden but the administrator is
    **not** created. Set both variables or neither.

## Storage and backups

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_BACKUP_DIR` | `./backups` | Directory for the `.vhb` database backups. **Mount it on a volume**, otherwise local copies are lost when the container is recreated. In the image it is `/var/lib/vpnhub/backups`. |
| `VPNHUB_PROVIDERS_FILE` | `./data/providers.yaml` | The provider catalog; it is edited in the panel → **written to disk**. Mount it on a volume to keep your edits. |

Backups are logical (a dump of rows through SQLAlchemy) and do not depend on the PostgreSQL version, so you can
restore them on another version of the database.

## Scheduler: monitoring and sync

Background jobs inside the panel's process. **They run in every replica** (there is no leader election).

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_MONITOR_ENABLED` | `true` | Background check that servers are reachable (a TCP probe of the SSH port). |
| `VPNHUB_MONITOR_INTERVAL` | `120` | Check interval, seconds. |
| `VPNHUB_MONITOR_TIMEOUT` | `5.0` | Timeout of one probe, seconds. |
| `VPNHUB_MONITOR_CONCURRENCY` | `16` | Simultaneous probes per tick. |
| `VPNHUB_SYNC_ENABLED` | `true` | Sync of the Amnezia state over SSH (heavier than the monitor). |
| `VPNHUB_SYNC_INTERVAL` | `300` | Sync interval, seconds. |

!!! danger "The scheduler and several replicas"
    With `replicas > 1` the scheduler starts in every pod: backups, monitoring and sync
    are duplicated (extra SSH load on your servers, competition for the backup volume). Keep
    the panel at **one replica** until the scheduler is moved out into a separate process. Migrations are safe
    with several replicas (serialized with an advisory lock); the scheduler is not.

## Migrations

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_RUN_MIGRATIONS` | `true` | Run `alembic upgrade head` at startup. With `false`, migrations are skipped (for example, if you run them as a separate step). |

Migrations at startup are serialized with a transactional advisory lock, so starting several
instances at once is safe: the second one waits for the first and sees the schema already updated.

## Updates

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_UPDATE_CHANNEL` | `stable` | Label of the update channel. |
| `VPNHUB_UPDATE_FEED_URL` | GitHub Releases of the product | Where to check for updates. By default, the official GitHub Releases (works out of the box). Supports the GitHub API format and a simple JSON feed `{"latest", "releases"}`. `off` (or empty) → offline mode (last known version from the cache). |

The "Update now" button in the "System" section applies the update with an available driver.
Priority: `command` → `webhook` → `k8s` → manual. If none is set, the button plainly
suggests updating the image by hand (see [Updating](updates.md)).

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_UPDATE_COMMAND` | `""` | **The command driver.** A shell command that applies the update; `{version}` is replaced with the target version. Empty → the next driver. |
| `VPNHUB_UPDATE_WEBHOOK_URL` | `""` | **The webhook driver.** An HTTP trigger of an external updater (for Watchtower from `selfupdate.compose.yaml` it is `http://watchtower:8080/v1/update`). |
| `VPNHUB_UPDATE_WEBHOOK_TOKEN` | `""` | Bearer token of the updater (in the compose overlay it is set through `VPNHUB_UPDATE_TOKEN`). |
| `VPNHUB_UPDATE_K8S` | `true` | **The k8s driver.** In a cluster it patches the image of its own Deployment through the API (needs the RBAC from `deploy/k8s/base/rbac.yaml`). Active only inside a pod; `false` → off. |
| `VPNHUB_UPDATE_K8S_DEPLOYMENT` | `vpnhub` | Name of the Deployment and container to patch (change it if you renamed the manifests). |

!!! danger "`VPNHUB_UPDATE_COMMAND` runs a shell"
    The value is executed as a shell command. Use only a value you trust, and do not let
    untrusted users set it: this is effectively remote code execution.

## Observability and API documentation

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_METRICS_TOKEN` | `""` | Token for `/metrics` (Prometheus). Set → `Authorization: Bearer <token>` or `?token=` is needed. Empty → the endpoint is **open** (close it on the reverse proxy or with a network policy; with an empty token a warning is written to the log at startup). The [install script](scripts.md) generates the token automatically; you will find it in `.env`. |
| `VPNHUB_DOCS_ENABLED` | `false` | Swagger (`/docs`), ReDoc (`/redoc`) and `/openapi.json`. Off by default (not needed in production, and they reveal the API surface). Turn them on for development. |

## Display and other settings

| Variable | Default | Purpose |
|---|---|---|
| `VPNHUB_VERSION` | `0.1.0` | The version shown in the interface (in the image it is set at build time from the release tag). |
| `VPNHUB_BUILT` | `""` | Build date (set in the image; empty → mtime of the code). |
| `VPNHUB_IMAGE` | `ghcr.io/alexeyshalaev/vpn-hub` | Image name in the manual update instructions. |
| `VPNHUB_EDITION` | `Community` | Edition label. |
| `VPNHUB_LOG_LEVEL` | `INFO` | Logging level. |
| `VPNHUB_SESSION_TTL_DAYS` | `30` | Session lifetime, days. |
| `VPNHUB_DEFAULT_REGION` | `RU` | Region used to parse phone numbers. |

---

**See also:** [Requirements](requirements.md) · [Docker Compose](compose.md) ·
[Kubernetes](kubernetes.md)
