# Run container (Hysteria2 = QUIC/UDP, серверу не нужен tun — это прокси, а не туннель на хосте)
hub_run() {
  sudo docker run -d --log-driver none --restart always --cap-add=NET_ADMIN "$@" \
    -p $HYSTERIA_PORT:$HYSTERIA_PORT/udp --name $CONTAINER_NAME $CONTAINER_NAME
}
# A fixed address: the rule of open_ports.sh leads to it and stays right after any restart.
# If the address cannot be had, the container works on its own port only.
hub_run --network amnezia-dns-net --ip $HYSTERIA_IP >/dev/null 2>&1 || {
  sudo docker rm -f $CONTAINER_NAME >/dev/null 2>&1
  hub_run
}
