#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export CIRCLE_PREBUILT=1
exec /bin/bash ./build-mac.sh --run
