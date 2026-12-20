#!/bin/sh
# Starts as root only long enough to see which group owns the mounted Docker
# socket, then runs home as the unprivileged app user with that group added.
# This keeps the Services section working without any per-host configuration.
set -eu

APP_ID=10001

# Already unprivileged (for example `--user`): nothing to drop, run as given.
if [ "$(id -u)" != "0" ]; then
    exec /app/home "$@"
fi

groups="$APP_ID"
host="${DOCKER_HOST:-unix:///var/run/docker.sock}"
case "$host" in
unix://*)
    socket="${host#unix://}"
    if [ -S "$socket" ]; then
        socket_gid="$(stat -c '%g' "$socket")"
        if [ "$socket_gid" != "$APP_ID" ]; then
            groups="$groups,$socket_gid"
        fi
    fi
    ;;
esac

exec setpriv --reuid "$APP_ID" --regid "$APP_ID" --groups "$groups" --no-new-privs /app/home "$@"
