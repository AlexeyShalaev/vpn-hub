sudo -n sh -s <<'VPNHUB_PORTS'
# The spare ports of Hysteria2 as they are now. A rule that something has cleared is put back.
# The container may have been made anew without the hub: then the rule leads nowhere.
run=/usr/local/sbin/vpnhub-hysteria-ports
[ -x $run ] || { echo "HUB_PORTS=none"; exit 0; }
at=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' $CONTAINER_NAME) || exit 1
port=$(sed -n 's/^to=.*://p' $run)
case " $at" in *" $HYSTERIA_IP "*) [ "$port" = "$HYSTERIA_PORT" ] ;; *) false ;; esac || { echo "HUB_PORTS=none"; exit 0; }
$run check || $run
if $run check; then sed -n 's/^range=/HUB_PORTS=/p' $run; else echo "HUB_PORTS=none"; fi
VPNHUB_PORTS
