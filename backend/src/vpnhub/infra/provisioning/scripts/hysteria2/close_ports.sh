sudo -n sh -s <<'VPNHUB_PORTS'
run=/usr/local/sbin/vpnhub-hysteria-ports
[ -e $run ] || exit 0
systemctl disable vpnhub-hysteria-ports.service >/dev/null 2>&1
$run remove
rm -f $run /etc/systemd/system/vpnhub-hysteria-ports.service
systemctl daemon-reload 2>/dev/null
true
VPNHUB_PORTS
