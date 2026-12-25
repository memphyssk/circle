#!/bin/bash
# Build outside the checkout so only the three runtime files are deployed.
set -euo pipefail
cd "$(dirname "$0")/.."
dest="${1:?provide an empty staging directory}"
mkdir -p "$dest"
if [ -n "$(ls -A "$dest")" ]; then echo "Use an empty staging directory" >&2; exit 1; fi
cp deploy/workspace/{Dockerfile,start.sh} "$dest/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$dest/circle-workspace" ./cmd/workspace
# The container drops root before exec, even when the builder used umask 077.
chmod 0755 "$dest/circle-workspace"
