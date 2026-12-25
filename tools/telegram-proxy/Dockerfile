# A throwaway "server": systemd, SSH and Docker inside one privileged container (see trial.py).
FROM debian:12
RUN apt-get update && apt-get install -y --no-install-recommends \
      systemd systemd-sysv dbus openssh-server sudo psmisc lsof iproute2 iptables nftables docker.io ca-certificates procps \
    && rm -rf /var/lib/apt/lists/* \
    && echo root:trial | chpasswd \
    && echo "PermitRootLogin yes" > /etc/ssh/sshd_config.d/trial.conf \
    && systemctl enable ssh docker
VOLUME /var/lib/docker
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
