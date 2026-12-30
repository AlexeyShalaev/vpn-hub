#!/bin/bash
# Runs rpm.sh of a folder in a container that starts like a computer, with systemd. For what rpm_vm.sh cannot do: the ARM
# computers of GitHub start no virtual ones.
#   rpm_container.sh <image> <folder>
set -eu
folder=$(realpath "$2")
docker build -q -t trial - <<END
FROM $1
RUN if command -v dnf; then dnf install -yq systemd sudo; else zypper --non-interactive install systemd sudo; fi
RUN useradd -m person && echo 'person ALL=(ALL) NOPASSWD: ALL' >/etc/sudoers.d/person
CMD ["/usr/lib/systemd/systemd"]
END
# GTK reads pictures in a sandbox (bwrap), and Ubuntu refuses one to programs that it does not know
sudo sysctl -q -w kernel.apparmor_restrict_unprivileged_userns=0
docker run -d --name trial --privileged --cgroupns=private --tmpfs /run --tmpfs /tmp --stop-signal SIGRTMIN+3 trial
sleep 5
docker cp "$folder" trial:/home/person/trial
docker exec trial chown -R person: /home/person/trial
code=0
docker exec -u person -e HOME=/home/person trial bash /home/person/trial/rpm.sh || code=$?
docker cp trial:/home/person/trial/shots "$folder/" || true
exit $code
