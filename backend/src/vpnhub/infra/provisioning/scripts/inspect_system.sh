sudo -n sh -s <<'VPNHUB_INSPECT'
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH; LC_ALL=C; export LC_ALL
. /etc/os-release
running=$(uname -r)
flavour=$(echo "$running" | sed -E 's/^[0-9.]+(\+[^-]*)?-([0-9]+-)?//')
echo "OS_ID=$ID"; echo "OS_VERSION=$VERSION_ID"; echo "OS_NAME=$PRETTY_NAME"
echo "KERNEL=$running"; echo "KERNEL_BUILD=$(uname -v)"
echo "KERNEL_PACKAGE=$(dpkg-query -W -f='${Version}' "linux-image-$running" 2>/dev/null)"
echo "KERNEL_INSTALLED=$({ ls /boot/vmlinuz-* 2>/dev/null | sed 's,^/boot/vmlinuz-,,' | grep -- "-$flavour\$"; echo "$running"; } | sort -V | tail -n 1)"
echo "LIVEPATCH=$(ls /sys/kernel/livepatch 2>/dev/null | head -n 1)"
echo "BOOT_ID=$(cat /proc/sys/kernel/random/boot_id)"
echo "CONTAINER=$(systemd-detect-virt -c 2>/dev/null)"
if [ -f /run/reboot-required ] || [ -f /var/run/reboot-required ]; then echo "REBOOT_REQUIRED=1"; fi
if command -v apt-get >/dev/null 2>&1; then echo "APT=1"; fi
if [ -d /run/systemd/system ]; then echo "SYSTEMD=1"; fi
if systemctl is-active kubelet k3s k3s-agent rke2-server rke2-agent 2>/dev/null | grep -qx active; then echo "KUBERNETES=1"; fi
if nft list table ip vpnhub_guard 2>/dev/null | grep -q drop || iptables -w 5 -t raw -C PREROUTING -p tcp -m u32 --u32 '0>>24&0x0f=6:15' -j DROP 2>/dev/null; then echo "GUARD=1"; fi
VPNHUB_INSPECT
