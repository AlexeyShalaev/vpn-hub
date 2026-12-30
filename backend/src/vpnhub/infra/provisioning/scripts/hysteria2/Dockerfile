FROM alpine:3.22
LABEL maintainer="vpn-hub"

# The version is repeated in infra/provisioning/component_versions.py. A new version needs new sums.
ARG HYSTERIA_VERSION="app/v2.14.1"

RUN apk add --no-cache curl bash openssl ca-certificates iptables ip6tables dumb-init

RUN mkdir -p /opt/amnezia/hysteria2
RUN echo -e "#!/bin/bash\ntail -f /dev/null" > /opt/amnezia/start.sh
RUN chmod a+x /opt/amnezia/start.sh

RUN set -eu; \
    case "$(uname -m)" in \
      x86_64) arch=amd64 sum=365d2ad2c8c3c5318930ed85f9ed2c204154af4159da327d44253f66fc200115 ;; \
      aarch64) arch=arm64 sum=01dc94b66fbe0b59e8ccfcc9884bf86436f705aa85d5ad91b41e4392edc2ac18 ;; \
      *) echo "Unsupported architecture $(uname -m)"; exit 1 ;; \
    esac; \
    curl -fsSL --retry 3 -o /usr/bin/hysteria \
      "https://github.com/apernet/hysteria/releases/download/${HYSTERIA_VERSION}/hysteria-linux-$arch"; \
    echo "$sum  /usr/bin/hysteria" | sha256sum -c -; \
    chmod a+x /usr/bin/hysteria

# QUIC-тюнинг: увеличенные UDP-буферы (иначе hysteria логирует предупреждение и режет скорость)
RUN echo -e " \n\
  net.core.rmem_max = 16777216 \n\
  net.core.wmem_max = 16777216 \n\
  " | sed -e 's/^\s\+//g' | tee -a /etc/sysctl.conf

ENV TZ=UTC

ENTRYPOINT [ "dumb-init", "/opt/amnezia/start.sh" ]
