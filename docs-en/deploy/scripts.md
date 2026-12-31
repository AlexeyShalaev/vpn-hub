# Install script

`install.sh` deploys the panel on **Docker Compose** with one command and no questions. It checks
the environment, puts the compose files in place, generates the secrets, starts the stack and **waits until the panel
really answers**. Everything a person has to decide fits into one flag, the **profile**.

## Four profiles

| Profile | Command | What you get |
|---|---|---|
| **Local** (default) | `curl -fsSL …/install.sh \| bash` | the panel at `http://localhost:8000`, the port is open only on this machine |
| **VPS with a domain** | `… \| bash -s -- --domain vpn.example.com` | **HTTPS right away**: Caddy + Let's Encrypt, the port is not exposed |
| **VPS without a domain** | `… \| sudo bash -s -- --ip auto` | **HTTPS on the IP address**: `https://IP:8443` with a real certificate, no domain to buy |
| **By IP without HTTPS** | `… \| bash -s -- --lan` | `http://IP:8000` on all interfaces, for a test/LAN, not for the internet |

=== "Try it locally"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh | bash
    ```

=== "VPS with a domain (HTTPS)"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
      | bash -s -- --domain vpn.example.com     # ← put your own domain here
    ```

    The script does it all: downloads the Caddy overlay, fills in the domain, turns on `VPNHUB_TRUSTED_PROXY`,
    checks the DNS record and whether ports 80/443 are free, and at the end prints what is left
    to do (usually an A record in DNS and opening 80/443 on the firewall). Caddy issues the certificate
    automatically as soon as the domain points to the server.

=== "VPS without a domain (HTTPS)"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh \
      | sudo bash -s -- --ip auto --install-docker
    ```

    The script finds the public IP of the server, installs Docker if it is missing and opens the panel at
    `https://IP:8443`. What it needs, and how a domain is better, is [below](#ip).

=== "Safer (download → read → run)"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.sh -o install.sh
    less install.sh          # read what the script is going to do
    bash install.sh --domain vpn.example.com
    ```

    `curl … | bash` runs code you have not seen. Downloading first gives you
    a chance to check the contents. To be even more careful, start with [`--dry-run`](#dry-run).

At the end the script prints the panel's address, a reminder about the master key and, as the last line,
machine-readable JSON (`{"url":…,"dir":…,"profile":…}`) for automation.

!!! danger "The script generates the master key: save it"
    `VPNHUB_MASTER_KEY` appears in `<directory>/.env`. The keys that encrypt the
    **SSH credentials of your servers** and your **backups** are derived from it. **If you lose it, it cannot be recovered.** Right after
    the installation, copy the value to a password manager, away from the server. The `.env` file is created
    with `0600` permissions; do not commit it.

!!! info "Installing over SSH with the default profile?"
    The port listens only on `127.0.0.1`, so the address will not open from your laptop. The script notices
    the SSH session and suggests three ways out: an SSH tunnel (`ssh -L 8000:127.0.0.1:8000 …`), `--domain`
    or `--lan`.

## HTTPS without a domain {#ip}

Let's Encrypt issues certificates for IP addresses too. `--ip auto` finds the public address of the server by itself,
`--ip 203.0.113.7` sets it by hand. Browsers and the app open such a panel without warnings.

- **Port 80 must stay open all the time**, both on the firewall of the server and in the settings of the hosting
  company: a certificate for an IP address lives for six days, and Caddy renews it by itself.
- The panel lives on port **8443**, so that 443 stays free for the VPN on the same server. `--https-port` sets another
  port, also for a domain.
- A public IPv4 address is needed. There are no certificates for an address of an inner network.
- **Passkeys do not work on an IP address**, browsers are made that way. Signing in with a password and a code works.
- If the server gets another address, run the script again with `--ip auto`.

When you get a domain, run the script with `--domain`: the secrets and the data stay in place.

## Running it again = configuring

`.env` is idempotent: secrets are never overwritten. But **flags you pass explicitly** change
the configuration of an existing installation, and the script prints an "old → new" diff:

```console
$ bash install.sh --domain vpn.example.com
[ ok ] COMPOSE_FILE: compose.yaml → compose.yaml:caddy.compose.yaml
[ ok ] VPNHUB_BASE_URL: http://localhost:8000 → https://vpn.example.com
[ ok ] VPNHUB_DOMAIN = vpn.example.com
```

This is how a local installation "grows up" to HTTPS with one command. To go back, use `--local`. The only things
a repeated run does not change are the **master key** and the **database** (see [below](#immutable)).

!!! warning "Environment variables do not count on a repeated run"
    On an existing installation **only CLI flags** change the configuration. Environment variables
    are used only at the first installation (so that a `VPNHUB_BASE_URL` left by accident in your shell
    profile does not overwrite a working panel).

## Flags

Every flag has an environment equivalent (in parentheses), which is handy for cloud-init/Terraform.

| Flag | Default | What it does |
|---|---|---|
| `--local` / `--lan` / `--domain D` / `--ip ADDR\|auto` | `--local` | The profile (mutually exclusive, see above). (`VPNHUB_LAN`, `VPNHUB_DOMAIN`, `VPNHUB_IP`) |
| `--https-port PORT` | `443`, `8443` for `--ip` | The port of HTTPS (`VPNHUB_HTTPS_PORT`). |
| `--install-docker` | — | Install Docker with Compose v2 if they are missing. Linux only, needs root (`VPNHUB_INSTALL_DOCKER`). |
| `--self-update` | — | Turn on the [update button in the panel](updates.md). It gives the panel access to Docker on the server, which means root. |
| `--external-db DSN` | — | Do not start a Postgres; connect to an external one (`DATABASE_URL`). Only for a new installation. |
| `--tag TAG` | `latest` | Image tag: `latest`, `1.2.3`, `1.2` (`VPNHUB_TAG`). |
| `--master-key HEX` | generated | Your own master key, for a move or a restore; only for a new installation (`VPNHUB_MASTER_KEY`). |
| `--admin-phone P` + `--admin-password W` | setup screen | Create an administrator at startup; strictly **as a pair** (`VPNHUB_ADMIN_PHONE/PASSWORD`). |
| `--base-url URL` | from the profile | Set the public address by hand (`VPNHUB_BASE_URL`). |
| `--http-addr ADDR` | from the profile | Where to publish the host port, in the form `host:port` (`VPNHUB_HTTP_ADDR`). |
| `--dir PATH` | `$HOME/vpn-hub` | Installation directory (`INSTALL_DIR`). `update.sh`/`uninstall.sh` need it too. |
| `--ref REF` | `master` | Branch/tag of the repository the compose files are downloaded from (`VPNHUB_REF`). |
| `--no-pull` | — | Do not pull the images in advance (CI/air-gapped) (`VPNHUB_NO_PULL`). |
| `--dry-run` | — | Show the actions without doing anything (`VPNHUB_DRY_RUN`). |
| `--lang ru\|en` | that of the system | The language of the installer, `update.sh` and `uninstall.sh`. They speak English unless the system is in Russian (`VPNHUB_LANG`). |

The script validates the input **before** it changes anything on the disk: it cuts off a scheme pasted by accident
with the domain (`https://Foo.Bar.com/x` → `foo.bar.com`), refuses the literal
`vpn.example.com`, and checks the administrator pair and the `host:port` format.

### External database

```sh
bash install.sh --domain vpn.example.com \
  --external-db 'postgresql+asyncpg://vpnhub:PA%40ss@db.example.com:5432/vpnhub?ssl=require'
```

The DSN is also checked before the installation: `postgres://` and `postgresql://` are automatically rewritten
to the required `postgresql+asyncpg://` (with a warning), if `ssl=` is missing for a
non-local host the script reminds you about `?ssl=require`, and `$` in the password is escaped for compose.
URL-encode special characters (`@`→`%40`, `:`→`%3A`). More in [External database](external-db.md).

### Moving and restoring {#immutable}

The script does not change the **master key** or the **database** of an existing installation. This protects you from
losing data. To move to a new machine, make a `.vhb` backup, install the panel again with
`--master-key <your previous key>` and restore from the backup
([First start → From backup](../guide/first-run.md#restore)).

### Preview without changes {#dry-run}

```sh
bash install.sh --dry-run --domain vpn.example.com
```

Prints all the steps (what it would download, what it would write to `.env`, which commands it would run) and does nothing.
It needs neither Docker nor a network.

## How it works inside

- The script writes the line `COMPOSE_FILE=compose.yaml:caddy.compose.yaml` to `.env` (for `--domain`).
  Docker Compose reads it by itself, so `update.sh`, `uninstall.sh` and any `docker compose …`
  from the installation directory always see the **whole** stack. You do not need a double `-f`.
- The domain gets into the `Caddyfile` through the placeholder `{$VPNHUB_DOMAIN}`; the file is not edited. For `--ip`
  it is `Caddyfile.ip` instead, and the same variable holds the address of the server.
- `VPNHUB_METRICS_TOKEN` is generated together with the secrets, so `/metrics` is closed from the first start
  ([Environment variables](configuration.md)).
- After `up` the script waits for `/healthz` (up to 2 minutes: the first start runs migrations) and, if the panel
  has not started, fails openly and gives you the command for the logs. With `--domain` and `--ip` it waits one more
  minute for the certificate. If there is none yet, the script only warns: Caddy asks for it again by itself.

## Updating

Update with the `update.sh` script from the same directory: it pulls the new image and recreates
the containers. **`.env` and the volumes (database, backups) are not touched.** The set of files comes from `COMPOSE_FILE`,
so the Caddy overlay survives updates.

```sh
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/update.sh | bash
```

To change the version, use the `--tag` flag (it writes `VPNHUB_TAG` to `.env`):

```sh
bash update.sh --tag 1.3.0        # updates $HOME/vpn-hub by default; for another directory use --dir PATH
```

!!! danger "Backup first"
    An update runs schema migrations. Make a `.vhb` backup in the panel before it: this is
    your rollback point. More about strategies and rolling back in [Updating](updates.md).

## Uninstalling

`uninstall.sh` is **safe** by default: the containers are removed, while the data volumes and `.env`
are kept (it asks for explicit confirmation before deleting the volumes).

```sh
curl -fsSL https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/uninstall.sh | bash
```

| Flag | Behavior |
|---|---|
| _(no flags)_ | Remove the containers, keep the volumes; asks `Удалить также ВСЕ данные (БД, бэкапы)? Необратимо. [y/N]` ("Also delete ALL the data (database, backups)? Cannot be undone."). |
| `--keep-data` | The same as the default, without the question about the volumes. |
| `--purge` | Also remove the **data volumes**, **irreversibly** and without a question. Then asks about the directory with `.env`. |
| `--dir PATH` | Installation directory (`$HOME/vpn-hub` by default). |

!!! danger "`--purge` destroys the data"
    After `--purge` you can recover only from an external `.vhb` backup, and only if you have saved the
    **master key**.

## Windows {#windows}

On Windows, Docker runs on top of **WSL2** (you need Docker Desktop). `install.ps1` does the same as
`install.sh`, including the profiles and running it again with parameters:

=== "Local"

    ```powershell
    irm https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.ps1 | iex
    ```

=== "With parameters"

    ```powershell
    irm https://raw.githubusercontent.com/AlexeyShalaev/vpn-hub/master/deploy/scripts/install.ps1 -OutFile install.ps1
    # read install.ps1, then:
    powershell -ExecutionPolicy Bypass -File .\install.ps1 -Domain vpn.example.com
    ```

The parameters mirror the bash flags: `-Domain`, `-Lan`, `-LocalOnly`, `-ExternalDb`, `-Tag`,
`-MasterKey`, `-AdminPhone`/`-AdminPassword`, `-BaseUrl`, `-HttpAddr`, `-InstallDir`, `-Ref`,
`-NoPull`, `-DryRun`. The environment equivalents are the same as for `install.sh`.

!!! info "Another way: the bash script in WSL2"
    Docker Desktop uses WSL2 anyway, so you can open Ubuntu in WSL2 and run the ordinary
    `install.sh` with all its flags.

---

**Next:** [First start and sign-in →](../guide/first-run.md) · [Updating →](updates.md) ·
[Environment variables →](configuration.md)
