#!/bin/bash

# This scripts copied from Amnezia client to Docker container to /opt/amnezia and launched every time container starts

# Go 1.24+ listens with MPTCP unless told otherwise: fewer ways into the kernel (CVE-2026-98432)
export GODEBUG=multipathtcp=0

echo "Container startup"

iptables -A INPUT -i lo -j ACCEPT
iptables -A INPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
iptables -A INPUT -p icmp -j ACCEPT
iptables -A INPUT -p tcp --dport 80 -j ACCEPT
iptables -A INPUT -p tcp --dport 443 -j ACCEPT
# XHTTP слушает на нестандартном порту (не 443) — открываем его явно, иначе INPUT DROP отрежет
iptables -A INPUT -p tcp --dport $XRAY_SERVER_PORT -j ACCEPT
iptables -P INPUT DROP

ip6tables -A INPUT -i lo -j ACCEPT
ip6tables -A INPUT -m state --state RELATED,ESTABLISHED -j ACCEPT
ip6tables -A INPUT -p ipv6-icmp -j ACCEPT
ip6tables -P INPUT DROP

# kill daemons in case of restart
killall -KILL xray

# start daemons if configured
if [ -f /opt/amnezia/xray/server.json ]; then (xray -config /opt/amnezia/xray/server.json); fi

tail -f /dev/null
