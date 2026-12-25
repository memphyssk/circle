#!/bin/sh
set -eu
umask 077
test "${RAILWAY_VOLUME_MOUNT_PATH:-}" = /data
test -d /data
mkdir -p /data/workspace
chown 65532:65532 /data/workspace
chmod 700 /data/workspace
exec su-exec 65532:65532 /usr/local/bin/circle-workspace
