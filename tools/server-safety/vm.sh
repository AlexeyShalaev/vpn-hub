#!/bin/bash
# Starts a virtual server for trial.py: the oldest cloud image its publisher still offers, so the kernel is an
# old one. Address 10.77.0.2, user "owner" with sudo. Run by .github/workflows/server-safety.yml.
# Usage: vm.sh <ubuntu|debian> <22.04|24.04|26.04|12|13> <work dir>
set -euo pipefail
distro=$1 version=$2 dir=$3
mkdir -p "$dir" && cd "$dir"

first() { curl -fsSL --retry 5 "$1" | grep -oE "href=\"$2/\"" | cut -d'"' -f2 | sort | head -n 1; }
case $distro in
  ubuntu)
    base=https://cloud-images.ubuntu.com/releases/$version/
    base=$base$(first "$base" 'release-[0-9]{8}[0-9.]*')
    image=$base"ubuntu-$version-server-cloudimg-amd64.img" ;;
  debian)
    name=$([ "$version" = 12 ] && echo bookworm || echo trixie)
    base=https://cloud.debian.org/images/cloud/$name/
    build=$(first "$base" '[0-9]{8}-[0-9]+')
    image=$base${build}debian-$version-generic-amd64-${build%/}.qcow2 ;;
esac
echo "image: $image"
curl -fsSL --retry 5 -o base.img "$image"
qemu-img create -q -f qcow2 -F qcow2 -b base.img disk.img 16G

ssh-keygen -q -t ed25519 -N '' -f key
cat > user-data <<CLOUD
#cloud-config
users:
  - name: owner
    shell: /bin/bash
    groups: [sudo]
    sudo: ALL=(ALL) NOPASSWD:ALL
    ssh_authorized_keys: ["$(cat key.pub)"]
CLOUD
echo "instance-id: trial" > meta-data
cat > network <<'NET'
version: 2
ethernets:
  lan:
    match: { macaddress: "52:54:00:77:00:02" }
    addresses: [10.77.0.2/24]
    routes: [{ to: 0.0.0.0/0, via: 10.77.0.1 }]
    nameservers: { addresses: [1.1.1.1, 8.8.8.8] }
NET
cloud-localds -N network seed.img user-data meta-data

sudo ip tuntap add trial0 mode tap
sudo ip addr add 10.77.0.1/24 dev trial0
sudo ip link set trial0 up
sudo sysctl -qw net.ipv4.ip_forward=1
sudo iptables -t nat -A POSTROUTING -s 10.77.0.0/24 ! -o trial0 -j MASQUERADE
sudo iptables -I FORWARD -i trial0 -j ACCEPT
sudo iptables -I FORWARD -o trial0 -j ACCEPT

sudo qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m "${MEMORY:-3072}" -display none -daemonize \
  -drive file=disk.img,if=virtio -drive file=seed.img,if=virtio,format=raw \
  -netdev tap,id=net0,ifname=trial0,script=no,downscript=no \
  -device virtio-net-pci,netdev=net0,mac=52:54:00:77:00:02 \
  -serial "file:$PWD/serial.log" -monitor "unix:$PWD/monitor,server,nowait"
sudo chmod 666 monitor serial.log

ssh=(ssh -i key -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 -o LogLevel=ERROR)
for _ in $(seq 60); do
  "${ssh[@]}" owner@10.77.0.2 'cloud-init status --wait >/dev/null; uname -a' && exit 0
  sleep 3
done
tail -n 40 serial.log
exit 1
