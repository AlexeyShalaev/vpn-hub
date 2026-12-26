# Kubernetes

Deploys VPN Hub to your cluster with ready-made **Kustomize** manifests (`deploy/k8s/`).
Choose this way if you already have a cluster and an Ingress controller and are used to deploying apps
with `kubectl` / GitOps. For a single VPS, [Docker Compose](compose.md) is simpler.

## Requirements

- A **Kubernetes 1.27+ cluster** (only stable APIs are used).
- **`kubectl`**: Kustomize is built in, and you apply with `kubectl apply -k` (no separate `kustomize` needed).
- An **Ingress controller** (for example, ingress-nginx): the base manifests expect `ingressClassName: nginx`.
- **cert-manager + a ClusterIssuer** for automatic TLS (the Ingress contains
  `cert-manager.io/cluster-issuer: letsencrypt-prod`).
- A **StorageClass** with `ReadWriteOnce` volumes, for the panel's PVC and (with the bundled database) the PostgreSQL volume.
- A **recovery master key**: generate it in advance with `openssl rand -hex 32`
  (see [Requirements → Master key](requirements.md#master-key)).

!!! info "The namespace is in restricted mode"
    The `vpnhub` namespace is labeled with the Pod Security Standard **`restricted`**. All manifests (the panel and Postgres)
    are written for it: the containers run as non-root, without privileges, with `drop: ["ALL"]`. Keep your own patches
    within the same limits, otherwise the pods will not pass admission.

## 1. Get the manifests

Clone the repository (or download the `deploy/k8s/` directory) and go into it. All the commands
below are run relative to `deploy/k8s/`.

```sh
git clone https://github.com/AlexeyShalaev/vpn-hub.git
cd vpn-hub/deploy/k8s
```

Directory structure:

| Path | What is inside |
|---|---|
| `base/` | namespace, configmap, the panel's PVC, Deployment, Service, Ingress + `kustomization.yaml`. Does not depend on the database. |
| `base/secret.example.yaml` | the **template** of the Secret; you copy it to `secret.yaml` and apply it by hand. |
| `overlays/bundled-db/` | base + the bundled **PostgreSQL 17** (Service + StatefulSet). |
| `overlays/external-db/` | base without a database; the address of your Postgres comes from `DATABASE_URL`. |

## 2. Create the namespace and the Secret

First create the namespace: the Secret and everything else live inside it.

```sh
kubectl apply -f base/namespace.yaml
```

Then copy the Secret template to `secret.yaml` and fill it in.

```sh
cp base/secret.example.yaml base/secret.yaml
```

Open `base/secret.yaml` and put the values into `stringData`:

| Key | Value |
|---|---|
| `VPNHUB_MASTER_KEY` | the result of `openssl rand -hex 32`. **Required on `https`.** |
| `POSTGRES_PASSWORD` | the password of the bundled Postgres (not needed for `overlays/external-db`). |
| `DATABASE_URL` | a DSN with the `asyncpg` driver. For the bundled database the host is **`vpnhub-postgres`** (the Service name). For an external one, it is the host of the managed Postgres, usually with `?ssl=require`. |

For the bundled database the string looks like this (the password must match `POSTGRES_PASSWORD`):

```
postgresql+asyncpg://vpnhub:YOUR_PASSWORD@vpnhub-postgres:5432/vpnhub
```

You can also set the first administrator here (`VPNHUB_ADMIN_PHONE` + `VPNHUB_ADMIN_PASSWORD`); otherwise the
setup screen opens at the first sign-in. Set **both** variables or neither.

Apply the Secret:

```sh
kubectl apply -f base/secret.yaml
```

!!! danger "Do not commit `secret.yaml`"
    `secret.yaml` contains the master key and the database password in plain text. Add it to `.gitignore`.
    For GitOps, do not put secrets in the repository as they are; use **SOPS**, **Sealed Secrets**
    or the **External Secrets Operator**.

!!! danger "The recovery master key"
    The keys that encrypt the **SSH credentials of your servers** and your
    **backups** are derived from `VPNHUB_MASTER_KEY`. **If you lose the key, you lose access to the secrets and cannot restore
    backups.** Keep it in a password manager, away from the cluster. On `https` the panel **does not
    start** with a default or empty key.

## 3. Choose an overlay and set the domain

There are two overlays:

=== "Bundled database (`bundled-db`)"

    Deploys the panel **and** PostgreSQL 17 as a StatefulSet with its own volume. Nothing external is needed.

=== "External database (`external-db`)"

    Only the panel. The address of your database comes from `DATABASE_URL` in the Secret (managed RDS / Cloud SQL / Neon /
    your own Postgres). `POSTGRES_PASSWORD` is not needed. Details are in [External database](external-db.md).

**Pin the image version.** In `overlays/<chosen>/kustomization.yaml` replace `latest` with
a specific release (semver or `major.minor`). Then `apply` is deterministic and you control the updates:

```yaml
images:
  - name: ghcr.io/alexeyshalaev/vpn-hub
    newTag: "1.2.3"
```

**Set your domain.** Replace `vpn.example.com` with your FQDN in `overlays/<chosen>/patch-ingress.yaml`
(Ingress host + the TLS `secretName`) and `patch-config.yaml` (`VPNHUB_BASE_URL`). Use the same domain **in both files**.

!!! warning "The domain, the Ingress and the master key must fit together"
    `VPNHUB_BASE_URL` must match `host` in the Ingress. On `https` (and production is always `https`) the panel
    requires a valid `VPNHUB_MASTER_KEY`; without it the pod does not start. If the `ingressClassName` of your
    controller is not `nginx`, or the ClusterIssuer is not called `letsencrypt-prod`, adjust
    `base/ingress.yaml` to your cluster.

## 4. Install to the cluster

Apply the overlay you chose (you have already applied `base/namespace.yaml` and the Secret above):

=== "Bundled database"

    ```sh
    kubectl apply -k overlays/bundled-db
    ```

=== "External database"

    ```sh
    kubectl apply -k overlays/external-db
    ```

Wait for the rollout to finish. The panel runs migrations at startup, which can take up to a few minutes:

```sh
kubectl -n vpnhub rollout status deploy/vpnhub
```

Check that the pods are `Running`:

```sh
kubectl -n vpnhub get pods
```

Expected output (with the bundled database there is also a Postgres pod):

```
NAME                      READY   STATUS    RESTARTS   AGE
vpnhub-6f8c9d7b5f-abcde   1/1     Running   0          2m
vpnhub-postgres-0         1/1     Running   0          2m
```

Open `https://<your-domain>`. You will see the sign-in form (or the **setup screen**, if you did not set
`VPNHUB_ADMIN_*`), where you create an administrator. The master key is already taken from the Secret.

!!! danger "Keep the panel at `replicas: 1`"
    The background **scheduler** (backups, monitoring, sync) starts **in every pod**;
    there is no leader election. With `replicas > 1` the jobs are duplicated: extra SSH load on your
    servers and competition for the backup volume. In the manifest, `replicas: 1` and `strategy: Recreate` are set
    on purpose. Do not add replicas until the scheduler is moved out into a separate process.

!!! info "Migrations are safe when you scale, the scheduler is not"
    Migrations at startup are serialized with a transactional advisory lock: even if pods happen to start
    in parallel, the second one waits for the first and sees the schema already updated. The scheduler has no such
    protection, which is one more reason to keep `replicas: 1`.

!!! info "Probes: `/readyz` and `/healthz`"
    The readinessProbe calls `/readyz`, which checks the database and answers **503 when it is unavailable**.
    So the pod is properly removed from the Service endpoints while the database is down. The startupProbe and
    livenessProbe call `/healthz` (no database), so startup and restarts do not depend on temporary problems
    with the database. Logs are in `kubectl -n vpnhub logs`, metrics at `/metrics`.

## Bundled PostgreSQL

The `bundled-db` overlay starts `postgres:17` as a single StatefulSet with a `ReadWriteOnce` volume (10Gi by
default, `volumeClaimTemplates`). The panel reaches it by the Service name, `vpnhub-postgres:5432`.

!!! warning "PGDATA is a subdirectory of the volume (already done)"
    In the StatefulSet, `PGDATA=/var/lib/postgresql/data/pgdata`: the data is in a **subdirectory** of the volume, not
    in its root. Otherwise `initdb` trips over `lost+found` on a fresh PVC. This is already in the manifest;
    do not remove it.

!!! danger "One StatefulSet = one primary without failover"
    `vpnhub-postgres` is a single instance (`replicas: 1`) with no replicas and no automatic failover.
    That is enough for family and friends. For a highly available database use the **CloudNativePG** operator (replicas,
    failover, backup) and connect the panel to it as to an external database through `DATABASE_URL`. This is an advanced scenario,
    see [External database](external-db.md).

## Updating and rolling back

To update, change the image tag and run `apply` again. First set `newTag` in
`overlays/<chosen>/kustomization.yaml` to the new version, then apply it and wait for the rollout:

```sh
kubectl apply -k overlays/bundled-db
kubectl -n vpnhub rollout status deploy/vpnhub
```

For a one-time change (without editing the file) you can also set the image like this:

```sh
kubectl -n vpnhub set image deploy/vpnhub vpnhub=ghcr.io/alexeyshalaev/vpn-hub:1.2.4
```

If something goes wrong, roll the Deployment back to the previous revision:

```sh
kubectl -n vpnhub rollout undo deploy/vpnhub
```

!!! danger "Make a backup before updating"
    An update runs database migrations. Before you change the version, make a `.vhb` backup (from the panel or the CLI) and
    make sure you have saved the master key: without it a backup cannot be restored. More about the update
    steps and pre-flight checks in [Updating](updates.md).

## Ingress controller

!!! warning "ingress-nginx is no longer developed"
    The **ingress-nginx** project reached its end of life in March 2026. The **Ingress API** itself remains stable and
    working, so the manifests will still apply. But on **new** clusters prefer the **Gateway API**
    or another supported Ingress controller (Traefik, Envoy Gateway and so on). To move
    existing Ingresses to the Gateway API there is a tool called **`ingress2gateway`**. If you already have
    ingress-nginx, you can stay on it until you migrate; nothing has to be torn down in a hurry.

---

**Next:** set up [HTTPS and domain →](reverse-proxy.md) or look at the
[Environment variables →](configuration.md) reference.
