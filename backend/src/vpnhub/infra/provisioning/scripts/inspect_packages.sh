sudo -n sh -s <<'VPNHUB_PACKAGES'
PATH=/usr/local/sbin:/usr/sbin:/sbin:$PATH; LC_ALL=C; export LC_ALL
command -v apt-get >/dev/null 2>&1 || exit 0
# an installation that brings Docker needs the package lists itself: stay out of its way
if command -v docker >/dev/null 2>&1; then timeout 90 apt-get -q update >/dev/null 2>&1; fi
apt-get -s -o Debug::NoLocking=1 --with-new-pkgs upgrade 2>/dev/null | awk '
  $1 == "Inst" { n++; if (tolower($0) ~ /security/) s++; if ($2 ~ /^linux-image-(unsigned-)?[0-9]/) { sub(/^linux-image-(unsigned-)?/, "", $2); print "KERNEL_OFFERED=" $2 } }
  $1 == "Conf" { done = 1 }
  /^[0-9]+ upgraded,/ { done = 1 }
  END { if (done) { print "UPDATES=" n + 0; print "SECURITY_UPDATES=" s + 0 } }'
VPNHUB_PACKAGES
