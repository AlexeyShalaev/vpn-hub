# Updating

How to update a VPN Hub instance to a new version of the **`ghcr.io/alexeyshalaev/vpn-hub`** image, for
every way of installing. The data (database, backups, provider catalog) lives in volumes and survives
recreating the container; only the app image is updated.

!!! danger "Back up the database first"
    Make a backup before every update: **System → Database backups → Create backup**.
    The new image runs schema migrations at startup, and **a migration may be irreversible**.
    The advisory lock protects against a race between several instances, but **not** against a "bad" migration. A fresh
    `.vhb` backup is the only way back if something goes wrong.

    `.vhb` backups are logical and do not depend on the PostgreSQL version, so you can restore them on another
    version of the database.

## Requirements

- A running instance deployed in one of the ways ([Compose](compose.md), [docker run](docker.md),
  [Kubernetes](kubernetes.md)).
- Access to the same `.env` / Secret and **the same volumes** (otherwise you lose the data).
- A fresh database backup (see the warning above).
- The saved **master key**. An update does not change it, but without it you cannot decrypt the secrets
  and backups.

## How an update works

A new version is a new image. At startup the container itself runs **`alembic upgrade head`** and
brings the database schema to the right revision. This is serialized with a **transactional advisory lock**: if
several instances start, the second waits for the first and sees the schema already updated, so a parallel
start is safe.

!!! warning "The scheduler is not the same as migrations"
    With several replicas the migrations are safe, but the **scheduler is not** (there is no leader election, it
    runs in every replica). Keep the app at **1 replica** so that backups, monitoring and
    sync are not duplicated. See [Environment variables](configuration.md).

## Choosing a tag

How reproducible your updates are depends on the tag.

| Tag | Example | Pros | Cons |
|---|---|---|---|
| `latest` | `:latest` | simple, always "the newest" | **not reproducible**: a `pull` can bring anything |
| `major.minor` | `:1.2` | automatic patches within the minor version, no surprises from a major one | pulls patches silently |
| Full semver | `:1.2.3` | reproducible, you update deliberately | you have to raise the tag by hand |
| By digest | `:1.2.3@sha256:…` | **a guarantee of the same image**, byte for byte | the most manual |

!!! tip "Pin the version in production"
    In production, pin the full `1.2.3` (or a digest) and raise the tag deliberately, after reading the changelog.
    `latest` is handy for a try, but it does not tell you what exactly you are running.

    To find the digest of the installed image: `docker image inspect ghcr.io/alexeyshalaev/vpn-hub:1.2.3 --format '{{index .RepoDigests 0}}'`.

## Docker Compose

=== "Option A: by hand"

    Change the version in `.env` if you are raising the tag (skip this step for `latest`):

    ```sh
    # in the installation directory, in .env
    VPNHUB_TAG=1.2.3
    ```

    Then pull the new image and recreate the containers that changed:

    ```sh
    docker compose pull
    docker compose up -d
    ```

    Remove the dangling old images so that they do not fill the disk:

    ```sh
    docker image prune -f
    ```

=== "Option B: with the script"

    If the instance was installed with the [script](scripts.md), update it with the script too. It pulls the images, recreates
    the containers and cleans up old images by itself, without touching `.env` and the volumes:

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/update.sh | bash
    ```

    To change the version, use the `--tag` flag (it writes `VPNHUB_TAG` to `.env`):

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/update.sh | bash -s -- --tag 1.2.3
    ```

    For another installation directory, use the `--dir PATH` flag (`$HOME/vpn-hub` by default).

Check that both containers are healthy again:

```sh
docker compose ps
```

```text
NAME          IMAGE                                    STATUS
vpnhub-app-1  ghcr.io/alexeyshalaev/vpn-hub:1.2.3      Up 12s (healthy)
vpnhub-db-1   postgres:17                              Up 30s (healthy)
```

!!! info "Volumes survive recreation"
    `docker compose up -d` recreates the app container, but the named volumes (`pgdata`,
    `backups`, `data`) stay in place, and no data is lost. You do **not** need to recreate the database.

!!! warning "The Caddy overlay: tie it to the stack in COMPOSE_FILE"
    If your HTTPS works through the Caddy overlay, the set of files must be fixed with the line
    `COMPOSE_FILE=compose.yaml:caddy.compose.yaml` in `.env` (`install.sh --domain` does this
    by itself). Then an update sees the whole stack. Without it, `docker compose up -d` recreates
    the app **without** the Caddy settings (`VPNHUB_TRUSTED_PROXY` is lost, Caddy becomes
    an orphan container). In this case `update.sh` gives a loud warning and shows you the line.

## A single `docker run`

Updating by hand works the same way as with Compose, only step by step. Pull the new image:

```sh
docker pull ghcr.io/alexeyshalaev/vpn-hub:1.2.3
```

Stop and remove the old container (this does not delete the volumes passed with `-v`):

```sh
docker stop vpn-hub
docker rm vpn-hub
```

Start it again with **the same volumes and the same environment** as the first time. Only the
image tag has changed:

```sh
docker run -d --name vpn-hub \
  --env-file .env \
  -p 127.0.0.1:8000:8000 \
  -v vpnhub-backups:/var/lib/vpnhub/backups \
  -v vpnhub-data:/var/lib/vpnhub/data \
  ghcr.io/alexeyshalaev/vpn-hub:1.2.3
```

!!! warning "Do not change the port inside the container"
    The app listens on `PORT` (`8000` by default), and the image's built-in `HEALTHCHECK` always calls
    `:8000/healthz`. Change the port **on the outside** (`-p 9000:8000`) and leave `8000` inside, otherwise
    the image's healthcheck breaks. More in [Environment variables](configuration.md).

Make sure the container is up and healthy:

```sh
docker ps
```

```text
CONTAINER ID   IMAGE                                 STATUS
a1b2c3d4e5f6   ghcr.io/alexeyshalaev/vpn-hub:1.2.3   Up 15s (healthy)
```

## Kubernetes

=== "Option A: edit the overlay (recommended)"

    Raise the tag in the overlay so that it stays in the manifests (`overlays/bundled-db/kustomization.yaml`
    or `overlays/external-db/kustomization.yaml`):

    ```yaml
    images:
      - name: ghcr.io/alexeyshalaev/vpn-hub
        newTag: "1.2.3"
    ```

    Apply it and wait for the rollout to finish:

    ```sh
    kubectl apply -k overlays/bundled-db
    kubectl -n vpnhub rollout status deploy/vpnhub
    ```

=== "Option B: quickly, with `set image`"

    A one-time update without editing files (the tag in the manifests stays old, so bring the
    overlay in line later):

    ```sh
    kubectl -n vpnhub set image deploy/vpnhub vpnhub=ghcr.io/alexeyshalaev/vpn-hub:1.2.3
    kubectl -n vpnhub rollout status deploy/vpnhub
    ```

Wait until the new pod is `Running` and ready:

```sh
kubectl -n vpnhub get pods
```

```text
NAME                          READY   STATUS    RESTARTS   AGE
vpnhub-7d9c8b6f4-abcde        1/1     Running   0          20s
```

!!! warning "A Secret/ConfigMap does not restart pods by itself"
    If you changed **only** a Secret or a ConfigMap (for example, the value of a variable), the pod does **not
    notice**: the image is the same. Make it read the environment again:

    ```sh
    kubectl -n vpnhub rollout restart deploy/vpnhub
    ```

!!! tip "Rolling back"
    If the new version misbehaves, roll back to the previous revision of the Deployment:

    ```sh
    kubectl -n vpnhub rollout undo deploy/vpnhub
    ```

    Rolling back the Deployment brings back the old image but **does not undo a database migration that has already run**. For that
    you need a backup. One more reason to make a `.vhb` before updating.

## Updating from the panel (the "Update now" button)

The **System** section shows the current version and, if a newer one is out, the "Update now" button.
The app cannot recreate its own container, so the button hands the restart over to
an external mechanism. The driver is chosen from the settings (priority `command` → `webhook` → `k8s`).
Until one is configured, the button plainly offers the manual way and does not fake any progress.

After you press it, the panel restarts, and the page waits for the new version to come back and reloads itself.
The data in PostgreSQL is kept, and migrations run at startup.

=== "Compose / scripts (webhook → Watchtower)"

    Installed with the script? Run it again with `--self-update`. By hand, add the
    `selfupdate.compose.yaml` overlay. It starts Watchtower in HTTP API mode
    (it updates **on request**, without periodic polling) and turns the button on:

    ```bash
    # in the directory with .env. If it already has a COMPOSE_FILE line, skip the first command and add :selfupdate.compose.yaml to the end of that line
    echo 'COMPOSE_FILE=compose.yaml:selfupdate.compose.yaml' >> .env
    echo "VPNHUB_UPDATE_TOKEN=$(openssl rand -hex 32)" >> .env
    docker compose up -d
    ```

    The button calls `http://watchtower:8080/v1/update`. Watchtower pulls the new image and recreates
    **only** the app container (by label). The tag must allow an update (`VPNHUB_TAG=latest`
    or a minor one, `:0.4`); if you pin an exact version, there is nothing to update.

=== "Kubernetes (native, RBAC)"

    The base `deploy/k8s/base` already contains `ServiceAccount vpnhub` + a `Role` with the `patch` right **only**
    to its own Deployment (`rbac.yaml`), and the Deployment refers to this SA. The button patches the image
    through the cluster API, and the kubelet performs the rollout. No separate updater is needed, and `kubectl` is not
    required in the image.

    ```bash
    kubectl apply -k deploy/k8s/overlays/bundled-db   # RBAC and serviceAccountName come with the base
    ```

    !!! warning "Update with `apply -k`, not only with `set image`"
        RBAC and `serviceAccountName` appear in the cluster **only** with `kubectl apply -k`.
        If you installed or updated the panel with `kubectl set image` (or your manifests are newer than the
        app), the pod runs under the `default` SA without rights. Before applying, the button makes a
        pre-check (SelfSubjectAccessReview) and, seeing that the rights are missing, plainly says "apply the RBAC"
        instead of giving a 403 error. To fix an existing installation:

        ```bash
        kubectl apply -f deploy/k8s/base/rbac.yaml
        kubectl -n vpnhub patch deployment vpnhub --type merge \
          -p '{"spec":{"template":{"spec":{"serviceAccountName":"vpnhub"}}}}'
        ```

    To turn it off: `VPNHUB_UPDATE_K8S=false`. The image patch will differ from `images: newTag` in the overlay.
    For GitOps, bring `newTag` in line after the update (the same as with `kubectl set image`).

=== "Your own command (command)"

    `VPNHUB_UPDATE_COMMAND` is any shell command that applies the update (`{version}` in it →
    the target version). It suits non-standard setups: a mounted `docker.sock`, writing
    a flag file that systemd on the host picks up, and so on. The value is executed as shell,
    so use only a value you trust.

## Scheduled automatic updates (optional)

Raising the image automatically is convenient for a home or non-critical instance, but it adds a risk: any
`pull` can bring an incompatible version **without you**.

!!! danger "Label only the app, not the database"
    Set up automatic updates so that they watch **only the app container**
    (`WATCHTOWER_LABEL_ENABLE=true` + a label on the `app` service). If the `db` container falls under
    automatic updates, you may suddenly get a **major PostgreSQL upgrade** (17→18). It
    requires a dump/restore and will break the database. Do **not** put the database under automatic updates.

An example for Compose with [Watchtower](https://github.com/nicholas-fedor/watchtower) (a maintained fork;
the original `containrrr/watchtower` was archived at the end of 2025):

```yaml
services:
  app:
    labels:
      com.centurylinklabs.watchtower.enable: "true"

  watchtower:
    image: ghcr.io/nicholas-fedor/watchtower:latest
    restart: unless-stopped
    environment:
      WATCHTOWER_LABEL_ENABLE: "true"    # watch ONLY the labeled services (app)
      WATCHTOWER_CLEANUP: "true"         # remove old images
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
```

!!! warning "Caveats of automatic updates"
    - Pin a **minor** tag (`:1.2`), not `:latest`. Then Watchtower brings patches but does not
      jump over a major version.
    - Watchtower needs access to `docker.sock`, which is effectively root on the host. The risk is not
      justified everywhere.
    - **For important production, go manual**: pin the version deliberately and update after reading
      the changelog. And still make a backup.

## Major PostgreSQL upgrade (17 → 18)

With the image pinned to `postgres:17` the database **will not jump** to 18 by itself: the tag fixes the major version. Changing the
major version of PostgreSQL requires a separate **dump/restore** procedure (the data directory `/var/lib/postgresql/data`
is not compatible between major versions); a simple `pull` cannot do it.

!!! tip "Logical backups move between versions"
    VPN Hub's `.vhb` backups are logical (a dump of rows) and **do not depend** on the PostgreSQL version.
    The simplest way to a new major version of the database: make a `.vhb`, start a clean database of the version you need,
    restore the backup in the panel.

---

**Next:** [Docker Compose](compose.md) · [Kubernetes](kubernetes.md) ·
[Install scripts](scripts.md) · [Environment variables](configuration.md)
