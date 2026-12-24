sudo -n sh -s <<'VPNHUB_GUARD'
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH
mkdir -p /usr/local/sbin
cat > /usr/local/sbin/vpnhub-guard <<'SCRIPT'
#!/bin/sh
# VPN Hub: drops incoming IPv4 TCP packets that carry IP options (CVE-2026-98432).
# Ordinary traffic never has them. The hook sees packets for the host and for its containers.
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH
if nft -f - 2>/dev/null <<'RULES'
table ip vpnhub_guard
delete table ip vpnhub_guard
table ip vpnhub_guard {
  chain prerouting {
    type filter hook prerouting priority -310; policy accept;
    ip protocol tcp ip hdrlength > 5 counter drop
  }
}
RULES
then exit 0; fi
set -- PREROUTING -p tcp -m u32 --u32 '0>>24&0x0f=6:15' -j DROP
iptables -w 5 -t raw -C "$@" 2>/dev/null || iptables -w 5 -t raw -I "$@"
SCRIPT
chmod 755 /usr/local/sbin/vpnhub-guard
cat > /etc/systemd/system/vpnhub-guard.service <<'UNIT'
[Unit]
Description=VPN Hub: drop IPv4 TCP packets with IP options
DefaultDependencies=no
Wants=network-pre.target
Before=network-pre.target shutdown.target
After=local-fs.target systemd-modules-load.service nftables.service
Conflicts=shutdown.target
PartOf=nftables.service
ReloadPropagatedFrom=nftables.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/vpnhub-guard
ExecReload=/usr/local/sbin/vpnhub-guard

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload && systemctl enable vpnhub-guard.service && systemctl restart vpnhub-guard.service && echo "FIX_GUARD_OK"
# Xray is built with Go 1.24, which listens with MPTCP unless told otherwise. Takes effect at the next start.
for c in amnezia-xray amnezia-xray-xhttp; do
  docker exec "$c" sh -c 'f=/opt/amnezia/start.sh; grep -q multipathtcp $f || sed -i "1a export GODEBUG=multipathtcp=0" $f' 2>/dev/null
done
true
VPNHUB_GUARD
