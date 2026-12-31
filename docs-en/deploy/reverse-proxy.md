# HTTPS and domain

How to publish the panel over **HTTPS on a domain**. A reverse proxy terminates TLS and passes requests
to the app. The app's own port is not exposed outside: the proxy reaches it over the internal network.

## Why you need this

A VPN control panel gives access to the SSH keys of your servers and to your backups. Publishing it
over **plain HTTP** is not safe. On `https` the panel behaves differently:

- **HSTS** is turned on (the browser remembers that the domain is HTTPS only);
- **a valid master key is required**: with a default or empty key the panel does not start on `https`.

In practice: set `VPNHUB_BASE_URL=https://your-domain` and **do not publish** the app's port
outside. Keep it on `127.0.0.1` (as in the default compose file) and let the proxy reach the
app by its service name in the internal docker network.

!!! danger "https needs a valid master key"
    As soon as `VPNHUB_BASE_URL` starts with `https://`, the app **refuses to start** with
    a default or empty key. Generate and set `VPNHUB_MASTER_KEY` (`openssl rand -hex 32`)
    **before** you switch to HTTPS. See [Requirements → Master key](requirements.md#master-key).

## Requirements

- A running VPN Hub stack (see [Docker Compose](compose.md)). The app listens on **8000** inside
  the container.
- A **domain** and access to its DNS: create an `A` record (and `AAAA` if you have IPv6) with the IP of this server.
- Ports **80/tcp** and **443/tcp** open on the firewall (80 is needed to issue the Let's Encrypt certificate).
- `VPNHUB_MASTER_KEY` set in `.env` (required on `https`).

---

## Option A: Caddy (the easiest, automatic TLS)

Caddy gets and renews the Let's Encrypt certificate by itself. The repository has a ready-made overlay,
`caddy.compose.yaml` + `Caddyfile`. The domain gets into it from the `VPNHUB_DOMAIN` variable,
so there is no need to edit files.

!!! tip "Installed with the script? It is all done"
    `install.sh --domain vpn.example.com` (also when you run it again over a working installation)
    downloads the overlay, sets all the variables and ties the overlay to the stack in `COMPOSE_FILE`.
    You do not need to do anything from this section. See [Install script](scripts.md).

!!! tip "No domain?"
    `install.sh --ip auto` opens the panel at `https://IP:8443` with a real certificate for the IP address.
    What it needs and what it cannot do: [HTTPS without a domain](scripts.md#ip).

For a manual Compose installation, add three lines to `.env`:

```sh title=".env"
COMPOSE_FILE=compose.yaml:caddy.compose.yaml
VPNHUB_DOMAIN=vpn.example.com
VPNHUB_BASE_URL=https://vpn.example.com
```

`COMPOSE_FILE` ties the overlay to the stack: any `docker compose up -d` (and `update.sh`) sees
both files, you do not need a double `-f`, and an update does not "take Caddy apart".

Check that DNS already points to the server and that ports 80/443 are open on the firewall:

```sh
dig +short vpn.example.com      # should return the IP of this server
```

Start the stack:

```sh
docker compose up -d
```

Make sure the containers are up and Caddy listens on 80/443:

```console
$ docker compose ps
NAME            IMAGE                                    STATUS         PORTS
vpnhub-app-1    ghcr.io/alexeyshalaev/vpn-hub:latest     Up (healthy)   127.0.0.1:8000->8000/tcp
vpnhub-caddy-1  caddy:2                                  Up             0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp
vpnhub-db-1     postgres:17                              Up (healthy)   5432/tcp
```

Open `https://vpn.example.com`. The panel now comes over HTTPS with a valid certificate. At the first
sign-in you see the setup screen (or the sign-in form, if the first administrator is set).

!!! info "The certificates live on a volume"
    Caddy keeps the issued certificates on the `caddy-data` volume. It is declared in the overlay. Do not delete it:
    when the container is recreated the certificates are reused, otherwise you risk hitting the
    Let's Encrypt rate limit. Caddy also listens on `443/udp`; this is HTTP/3 and needs no extra setup.

!!! tip "Do not publish the app's port outside"
    In the default `compose.yaml` the app's port is mapped to `127.0.0.1:8000`, and Caddy reaches it over the
    internal network as `app:8000`. Leave it that way: only Caddy's 80/443 face the outside. There is no need to change
    `VPNHUB_HTTP_ADDR` to `0.0.0.0` when you use a proxy.

---

## Option B: Traefik v3

If you already have Traefik v3 as an edge router, add **labels** to the app (Traefik gets
the certificate itself through the configured `certresolver`). The app's port is 8000.

```yaml title="fragment of the app service in compose"
services:
  app:
    image: ghcr.io/alexeyshalaev/vpn-hub:${VPNHUB_TAG:-latest}
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.vpnhub.rule=Host(`vpn.example.com`)"
      - "traefik.http.routers.vpnhub.entrypoints=websecure"
      - "traefik.http.routers.vpnhub.tls.certresolver=le"
      - "traefik.http.services.vpnhub.loadbalancer.server.port=8000"
```

Do not publish the app's port with `ports:`. Traefik reaches the container over the shared docker network.
In `.env` also set `VPNHUB_BASE_URL=https://vpn.example.com` and `VPNHUB_TRUSTED_PROXY=1`
(the panel is behind a proxy; otherwise the rate limit counts all clients as one IP). The `certresolver`
(`le` here) must be defined in the static configuration of Traefik itself.

---

## Option C: nginx

nginx terminates TLS and proxies to the app. The app's port must be reachable for
nginx: if nginx is on the same host, keep the mapping to `127.0.0.1:8000`.

```nginx title="fragment of the nginx server block"
server {
    listen 443 ssl;
    server_name vpn.example.com;

    ssl_certificate     /etc/letsencrypt/live/vpn.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/vpn.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8000;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
    }
}
```

The certificate is issued separately (for example, with `certbot`). Also set
`VPNHUB_BASE_URL=https://vpn.example.com` and `VPNHUB_TRUSTED_PROXY=1`: only then does the panel
trust `X-Forwarded-For`/`X-Forwarded-Proto` from this config.

---

## Kubernetes

In Kubernetes, HTTPS works differently: the **Ingress** terminates TLS, and
**cert-manager** issues the certificate. The domain and TLS are set in `overlays/*/patch-ingress.yaml` (Ingress host) and
`patch-config.yaml` (`VPNHUB_BASE_URL`). We do not repeat it here, see [Kubernetes](kubernetes.md).

---

## A second domain {#second-domain}

It gives the hub a [spare address](../admin/system.md#addresses), or moves it to a new domain. Give the second domain an `A`
record with the same server, and then:

=== "Caddy"

    List both domains in `.env` with a comma and a space, and run `docker compose up -d`. Caddy gets the certificate for the
    second one itself.

    ```sh title=".env"
    VPNHUB_DOMAIN="vpn.example.com, hub.example.net"
    VPNHUB_BASE_URL=https://vpn.example.com
    ```

=== "Traefik"

    ```yaml
    - "traefik.http.routers.vpnhub.rule=Host(`vpn.example.com`) || Host(`hub.example.net`)"
    ```

=== "nginx"

    Add the name to `server_name` and issue a certificate for both domains.

    ```nginx
    server_name vpn.example.com hub.example.net;
    ```

=== "Kubernetes"

    Add a second rule with the same service to the Ingress, and the second domain to `tls.hosts`.

There is still one `VPNHUB_BASE_URL`, the main address. Enter the second one in the panel: **System** → **"Addresses of the
hub"**.

---

## Headers and HTTPS

The app takes its external scheme and address from `VPNHUB_BASE_URL`, **not** from the proxy headers. Set
the public `https` address there. When the panel sees the `https` scheme, it:

- sends the **HSTS** header;
- marks the session cookie with the **`Secure`** flag;
- applies the protection "do not start with the built-in key on `https`".

The panel takes proxy headers into account **only with `VPNHUB_TRUSTED_PROXY=1`** (otherwise they could be
forged from outside):

- **`X-Forwarded-For`** is the real client IP for the rate limit and the session
  logs. Without it the limits and logs show the proxy's IP, and the shared rate limit starts banning
  all users at once;
- **`X-Forwarded-Proto`** is what gives the session cookie its `Secure` flag behind a TLS-terminating
  proxy.

`X-Forwarded-Host` / `Host` are never read. The Caddy overlay turns on
`VPNHUB_TRUSTED_PROXY=1` by itself; behind **your own** Traefik/nginx set it in `.env` by hand (the examples
above already pass both headers). Do not turn this variable on when the panel is accessed directly,
without a proxy: a forged `X-Forwarded-For` would let people get around the rate limit.

!!! warning "The scheme in VPNHUB_BASE_URL must match the real one"
    If people open the panel over `https`, `VPNHUB_BASE_URL` must also be
    `https://<your-domain>`. Otherwise the panel treats the connection as unencrypted: the session cookie does not get
    the `Secure` flag, and HSTS is not sent. Use your public domain: the panel shows it
    as "Instance address". The panel builds invite links from the address in the browser, not from this
    variable, so the domain here does not affect them.

---

**Next:** [Docker Compose →](compose.md) · [Kubernetes →](kubernetes.md) ·
[Requirements →](requirements.md)
