FROM alpine:3.22
LABEL org.vpnhub.app="telegram"

# The program is not part of VPN Hub: the server takes the official release of telemt and checks its sum.
# The version is repeated in infra/provisioning/telegram_proxy.py.
ARG TELEMT_VERSION="3.5.17"

RUN set -eu; \
    case "$(uname -m)" in \
      x86_64) sum=f1591635849e0aad31f147692b21726da2f49499aae3ece79f8760c92925133a ;; \
      aarch64) sum=c80b0159b41cf410b2a87cf62676d67a16a537bd7207602b60dd9ce56e14d1f6 ;; \
      *) echo "Unsupported architecture $(uname -m)"; exit 1 ;; \
    esac; \
    wget -q -O /tmp/telemt.tar.gz \
      "https://github.com/telemt/telemt/releases/download/${TELEMT_VERSION}/telemt-$(uname -m)-linux-musl.tar.gz"; \
    echo "$sum  /tmp/telemt.tar.gz" | sha256sum -c -; \
    tar -xzf /tmp/telemt.tar.gz -C /usr/local/bin telemt; \
    rm /tmp/telemt.tar.gz; \
    adduser -D -H -u 10001 telemt; \
    install -d -o telemt -g telemt -m 700 /data

USER telemt

# The hub writes the settings after the container has started
ENTRYPOINT ["/bin/sh", "-c", "until [ -s /data/config.toml ]; do sleep 0.2; done; exec telemt /data/config.toml"]
