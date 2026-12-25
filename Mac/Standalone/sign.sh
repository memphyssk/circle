#!/usr/bin/env bash
set -euo pipefail
app="$1"
base="$(cd "$(dirname "$0")" && pwd -P)"
if [[ ! -f "$app/Contents/MacOS/Circle" || ! -f "$app/Contents/Helpers/circle" || ! -f "$app/Contents/Helpers/relay" || -L "$app" ]]; then
  echo "Expected a staged Circle.app containing the Mac executable and both helpers" >&2
  exit 1
fi
"$base/rcodesign" -C /dev/null sign --timestamp-url none \
  --entitlements-xml-file "$base/Circle.entitlements" \
  --code-signature-flags runtime \
  --code-signature-flags Contents/Helpers/circle:runtime \
  --code-signature-flags Contents/Helpers/relay:runtime \
  --binary-identifier Contents/Helpers/circle:com.circle.desktop.agent \
  --binary-identifier Contents/Helpers/relay:com.circle.desktop.relay "$app"
python -B "$base/verify.py" "$app"
