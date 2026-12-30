sudo -n sh -s <<'VPNHUB_PORTS'
# Spare UDP ports of Hysteria2 (port hopping): packets to a range of ports go to the port of the container.
# May run any number of times. A server that once got a range keeps it: people have it in their settings.
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH
run=/usr/local/sbin/vpnhub-hysteria-ports
at=$(docker inspect -f '{{with index .NetworkSettings.Networks "amnezia-dns-net"}}{{.IPAddress}}{{end}}' $CONTAINER_NAME 2>/dev/null)
[ "$at" = "$HYSTERIA_IP" ] || { echo "HUB_PORTS=none"; exit 0; }

busy() { # first and last UDP port of everything that already has a use
  ss -Hlun 2>/dev/null | awk '{ sub(/.*:/, "", $4); print $4 }'
  docker inspect -f '{{range $k, $v := .HostConfig.PortBindings}}{{range $v}}{{$k}} {{.HostPort}}{{"\n"}}{{end}}{{end}}' \
    $(docker ps -aq) 2>/dev/null | sed -n 's/^[0-9-]*\/udp //p'
  iptables -w 5 -t nat -S PREROUTING 2>/dev/null | sed -n 's/.*-p udp.* --dports\{0,1\} \([0-9:]*\).*/\1/p'
}
range=$(sed -n 's/^range=\([0-9]*-[0-9]*\)$/\1/p' $run 2>/dev/null)
if [ -z "$range" ]; then
  range=$(busy | tr ':-' '  ' | awk '
    $1 != "" { n++; lo[n] = $1 + 0; hi[n] = ($2 == "" ? $1 : $2) + 0 }
    END {
      for (a = 20000; a < 50000; a += 1000) {
        for (i = 1; i <= n && (hi[i] < a || lo[i] > a + 999); i++);
        if (i > n) { print a "-" a + 999; exit }
      }
    }')
fi
[ -n "$range" ] || { echo "HUB_PORTS=none"; exit 0; }

mkdir -p /usr/local/sbin
{ printf '#!/bin/sh\nrange=%s\nto=%s:%s\n' "$range" "$HYSTERIA_IP" "$HYSTERIA_PORT"; cat <<'SCRIPT'; } > $run
# VPN Hub: UDP packets to the ports of the range go to Hysteria2.
# Without arguments: put the rule. check: is it there. remove: take it away.
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH
rule() {
  iptables -w 5 -t nat "$1" PREROUTING -p udp -m addrtype --dst-type LOCAL -m udp \
    --dport "$(echo $range | tr - :)" -j DNAT --to-destination "$to" 2>/dev/null
}
case "$1" in
  check) nft list table ip vpnhub_hysteria 2>/dev/null | grep -q "dport $range .*dnat to $to" || rule -C; exit ;;
  remove) nft delete table ip vpnhub_hysteria 2>/dev/null; while rule -D; do :; done; exit 0 ;;
esac
if nft -f - 2>/dev/null <<RULES
table ip vpnhub_hysteria
delete table ip vpnhub_hysteria
table ip vpnhub_hysteria {
  chain prerouting {
    type nat hook prerouting priority -110; policy accept;
    fib daddr type local udp dport $range counter dnat to $to
  }
}
RULES
then while rule -D; do :; done; exit 0; fi
rule -C || rule -I
SCRIPT
chmod 755 $run
cat > /etc/systemd/system/vpnhub-hysteria-ports.service <<'UNIT'
[Unit]
Description=VPN Hub: spare UDP ports of Hysteria2
DefaultDependencies=no
Wants=network-pre.target
Before=network-pre.target shutdown.target
After=local-fs.target systemd-modules-load.service nftables.service netfilter-persistent.service
Conflicts=shutdown.target
PartOf=nftables.service
ReloadPropagatedFrom=nftables.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/vpnhub-hysteria-ports
ExecReload=/usr/local/sbin/vpnhub-hysteria-ports

[Install]
WantedBy=multi-user.target
UNIT
{ systemctl daemon-reload && systemctl enable vpnhub-hysteria-ports.service \
  && systemctl restart vpnhub-hysteria-ports.service; } >/dev/null 2>&1
$run check || $run
if $run check; then echo "HUB_PORTS=$range"; else echo "HUB_PORTS=none"; fi
VPNHUB_PORTS
