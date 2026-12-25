#!/bin/bash
set -euo pipefail
export TMPDIR="$PWD/.."
project="$(cd ../../Circle && pwd -P)"
(cd "$project"; python3 -B tools/release.py check --prebuilt; sha256sum -c prebuilt/SHA256SUMS)
bash link.sh
python -B icon.py
app=$(mktemp -d "$PWD/bundle-XXXXXXXX")/Circle.app
contents="$app/Contents"
mkdir -p "$contents"/{Helpers,Resources,MacOS}
install -m 755 Circle "$contents/MacOS/Circle"
install -m 755 "$project"/prebuilt/{circle,relay} "$contents/Helpers/"
install -m 644 "$project"/Mac/Info.plist "$contents/"
install -m 644 Circle.icns "$project"/Mac/Bridge.js "$project"/docs/THIRD_PARTY_NOTICES.txt "$contents/Resources/"
cp -R "$project"/{Extension,web} "$contents/Resources/"
find "$contents/Resources" -type f -exec chmod 644 {} +
find "$app" -type d -exec chmod 755 {} +
bash ../sign/sign.sh "$app"
python -B audit.py "$contents/MacOS/Circle"
python3 -B "$project/tools/release.py" check --app "$app"
python -B verify_loads.py "$app"
printf '%s\n' "$app" > app.path
