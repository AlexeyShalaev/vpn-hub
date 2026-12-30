#!/bin/bash
# Runs rpm.sh of a folder in Fedora on a virtual computer: a container has no SELinux and no network of its own system.
#   rpm_vm.sh <folder>
set -eu
folder=$(realpath "$1")
image=https://download.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2
sum=50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0
cd "$(mktemp -d)"
curl -fsSL --retry 5 -o fedora.qcow2 "$image"
echo "$sum  fedora.qcow2" | sha256sum -c
qemu-img resize -q fedora.qcow2 +8G
ssh-keygen -q -t ed25519 -N '' -f key
printf '#cloud-config\nssh_authorized_keys: ["%s"]\n' "$(cat key.pub)" >user-data
cloud-localds seed.img user-data
sudo qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m 5G -display none -daemonize -serial file:console.log \
  -drive file=fedora.qcow2,if=virtio -drive file=seed.img,if=virtio,format=raw \
  -nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22
options=(-i key -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 -o ServerAliveInterval=30)
for try in {1..60}; do
  ssh -p 2222 "${options[@]}" fedora@127.0.0.1 cloud-init status --wait && break || sleep 3
  [ "$try" != 60 ] || { sudo tail -50 console.log; exit 1; }
done
scp -qr -P 2222 "${options[@]}" "$folder" fedora@127.0.0.1:trial
code=0
ssh -p 2222 "${options[@]}" fedora@127.0.0.1 'cat /etc/fedora-release; bash trial/rpm.sh' || code=$?
scp -qr -P 2222 "${options[@]}" fedora@127.0.0.1:trial/shots "$folder/" || true
exit $code
