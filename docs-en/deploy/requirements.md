# Requirements

Before you deploy VPN Hub, check the platform, versions, ports and resources. The panel is
**one container** (API + web interface + scheduler + migrations at startup) and **PostgreSQL**.

## Platform

| Component | Requirement |
|---|---|
| **OS** | Any Linux with Docker (production) or a Kubernetes cluster. macOS/Windows only for a local test. |
| **Architecture** | `linux/amd64` and `linux/arm64` (Apple Silicon, ARM VPS such as Oracle Ampere / AWS Graviton). The image is multi-arch, so the native one is pulled. |
| **Docker** | Docker Engine 20.10+ and the **Compose v2** plugin (the command is `docker compose`, not `docker-compose`). To check: `docker compose version`. |
| **Kubernetes** | 1.27+ (only stable APIs are used). You need `kubectl`; Kustomize is built in (`kubectl apply -k`). |
| **PostgreSQL** | **17** is recommended. The panel uses no PostgreSQL extensions, so 14+ works too; CI runs on 17. |

!!! info "Compose v2"
    If `docker compose version` does not work and you only have the old `docker-compose`, update
    Docker to a current version with the Compose v2 plugin. The deployment instructions expect `docker compose`.

## Resources

The panel is light: it **manages** servers and does not pass VPN traffic through itself. For family and friends
the minimum is enough.

| Profile | vCPU | RAM | Disk |
|---|---|---|---|
| Minimum (panel + bundled Postgres) | 1 | 1 GB | 10 GB |
| Comfortable | 2 | 2 GB | 20 GB |
| External database (panel only) | 1 | 512 MB | 5 GB |

The disk holds the PostgreSQL data, the `.vhb` backups and the provider catalog.

## Ports

| Port | Direction | Purpose | Required |
|---|---|---|---|
| **8000/tcp** | inbound | HTTP interface and API of the panel | yes (if there is no reverse proxy) |
| **80, 443/tcp** | inbound | HTTP/HTTPS through a reverse proxy (Caddy/Traefik/nginx) | when published on a domain |
| **5432/tcp** | internal | PostgreSQL (container to container, **not** published outside) | — |
| **22/tcp** (or your SSH port) | **outbound** | the panel connects to your VPN servers over SSH (installation/monitoring/sync) | yes |
| **443/tcp** | outbound | loading the lists of [ads and fraud](../admin/system.md#guard) once a day: `raw.githubusercontent.com`, `cbr.ru` | — |
| **443/tcp** | outbound | the [check of a server from other networks](../owner/servers.md#outside), only by the button or if it is turned on: `api.globalping.io` | — |

The panel's service HTTP endpoints are `/healthz` (liveness), `/readyz` (database check) and `/metrics`
(Prometheus). There is no need to publish them outside.

!!! warning "Outbound SSH"
    VPN Hub installs and maintains the VPN on your servers **over SSH**. The SSH port of every managed server
    must be reachable from the panel's host. If there is a firewall between them, allow outbound
    connections to the ports you need.

## Recovery master key {#master-key}

This is the most important security setting. One **master key** gives two subkeys through HKDF:
one encrypts the **SSH credentials of your servers** (and other secrets), the other encrypts the **backups**.

Order of sources: `VPNHUB_MASTER_KEY` (environment) → the value in the database (set on the setup screen).

=== "Set in the environment (recommended for production)"

    ```sh
    openssl rand -hex 32     # generate a key
    ```
    Put the result in `VPNHUB_MASTER_KEY` (in `.env`, in a Secret or in the container's environment).

=== "Set on the setup screen"

    Leave `VPNHUB_MASTER_KEY` unset. At the first sign-in on an empty database the setup screen opens, and you
    type the key there. It is saved in the instance's database, so the panel can decrypt the secrets after
    a restart. You need to enter the key again only when you restore onto a clean database.

!!! danger "What to remember about the master key"
    - **A lost key cannot be recovered**: without it you cannot decrypt the SSH credentials of your servers or
      restore `.vhb` backups. Keep it in a password manager, **away** from the server.
    - On an `https` address (`VPNHUB_BASE_URL=https://…`) the panel **refuses to start** with
      a default or empty key. This protects you from encrypting with a key known from the repository.
    - `VPNHUB_MASTER_KEY` is the **only** source of the encryption key (there is no separate secret key).

## What to choose for your level of experience

- **Never worked with Docker** → [Install script](scripts.md): one command, everything starts by itself.
- **Know Docker, have one server** → [Docker Compose](compose.md).
- **Already have PostgreSQL** → [External database](external-db.md).
- **Have a cluster** → [Kubernetes](kubernetes.md).

---

**Next:** choose a way: [Docker Compose →](compose.md) · [Scripts →](scripts.md) ·
[Kubernetes →](kubernetes.md)
