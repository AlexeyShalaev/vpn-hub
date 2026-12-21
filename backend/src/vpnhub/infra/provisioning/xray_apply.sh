# Run on the Docker host. Only fixed options reach argv. JSON arrives on stdin.
container=$1
config_hash=$2
table_hash=$3
restart=$4

inside() {
    sudo -n docker exec "$container" sh -ec "cd /opt/amnezia/xray; $1"
}

# start.sh keeps the container alive even if Xray fails. Check the process itself.
restart_and_check() {
    sudo -n docker restart "$container" >/dev/null || return 1
    for i in 1 2 3 4 5; do
        if inside 'pidof xray' >/dev/null; then
            sleep 1
            inside 'pidof xray' >/dev/null
            return $?
        fi
        sleep 1
    done
    return 1
}

# A leftover directory after a disconnect blocks further writes until inspected.
inside 'umask 077; mkdir .hub-edit' || exit 40
sudo -n docker exec -i "$container" sh -ec '
    cd /opt/amnezia/xray
    umask 077
    IFS= read -r config
    printf "%s\n" "$config" > .hub-edit/next.json
    if [ "$2" != skip ]; then
        IFS= read -r rows
        printf "%s\n" "$rows" > .hub-edit/rows
    fi
    xray run -test -config .hub-edit/next.json >/dev/null 2>&1 || exit 41
    cp server.json .hub-edit/previous.json
    printf "%s  %s\n" "$1" server.json | sha256sum -c - >/dev/null || exit 42
    if [ "$2" = missing ]; then
        test ! -e clientsTable || exit 42
    elif [ "$2" != skip ]; then
        cp clientsTable .hub-edit/previous-rows
        printf "%s  %s\n" "$2" clientsTable | sha256sum -c - >/dev/null || exit 42
    fi
' sh "$config_hash" "$table_hash"
rc=$?
if [ "$rc" != 0 ]; then
    inside 'rm -rf .hub-edit' || exit 45
    case "$rc" in
        41|42) exit "$rc" ;;
        *) exit 43 ;;
    esac
fi

apply_changes() {
    if [ "$table_hash" != skip ]; then
        inside 'mv .hub-edit/rows clientsTable' || return 1
    fi
    if [ "$restart" = yes ]; then
        inside 'mv .hub-edit/next.json server.json' || return 1
        restart_and_check || return 1
    fi
}

if ! apply_changes; then
    case "$table_hash" in
        missing) inside 'rm -f clientsTable' || exit 45 ;;
        skip) ;;
        *) inside 'mv .hub-edit/previous-rows clientsTable' || exit 45 ;;
    esac
    if [ "$restart" = yes ]; then
        inside 'mv .hub-edit/previous.json server.json' || exit 45
        restart_and_check || exit 45
    fi
    inside 'rm -rf .hub-edit' || exit 45
    exit 44
fi
inside 'rm -rf .hub-edit' || exit 45
