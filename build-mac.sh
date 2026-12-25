#!/bin/bash
# Builds on macOS with Apple Command Line Tools. Optional CIRCLE_SIGN_IDENTITY
# selects a real signing identity. No certificates are required for local use.
set -euo pipefail

cd "$(dirname "$0")"
root="$(pwd -P)"
if [[ "$(uname -s)" != Darwin ]]; then
    echo "Circle needs macOS 14+ and Apple's Command Line Tools to build the window." >&2
    exit 1
fi
if [[ "$(uname -m)" != arm64 ]]; then
    echo "Use a native Apple Silicon Terminal to build Circle on an Apple Silicon Mac." >&2
    exit 1
fi
if [[ "${1:-}" != "" && "${1:-}" != "--run" ]]; then
    echo "Usage: bash build-mac.sh [--run]" >&2
    exit 1
fi

if ! sdk="$(xcrun --sdk macosx --show-sdk-path)" || ! xcrun --find swiftc >/dev/null; then
    echo "Install the Apple Command Line Tools with xcode-select --install, then retry." >&2
    exit 1
fi
for asset in web/index.html Extension/manifest.json Mac/Bridge.js Mac/Info.plist; do
    [[ -s "$asset" ]] || { echo "Missing required file: $asset" >&2; exit 1; }
done
python3 -B tools/release.py check
mkdir -p "$root/dist"
stage="$(mktemp -d "$root/dist/.build.XXXXXXXX")"
dest="$root/dist/Circle.app"
cleanup() {
    if [[ -d "$stage/previous.app" && ! -e "$dest" ]]; then
        mv "$stage/previous.app" "$dest"
    fi
    rm -rf "$stage"
}
trap cleanup EXIT
app="$stage/Circle.app"
contents="$app/Contents"
helpers="$contents/Helpers"
resources="$contents/Resources"
mkdir -p "$helpers" "$resources" "$contents/MacOS"

# Fallback to the supplied binaries if Go is absent or older than the module.
# Never silently switch binaries after a Go build error.
build_go=0
if [[ "${CIRCLE_PREBUILT:-0}" != 1 ]] && command -v go >/dev/null; then
    version="$(GOTOOLCHAIN=local go version | awk '{print $3}')"
    if [[ "$version" =~ ^go1\.([0-9]+) ]] && (( BASH_REMATCH[1] >= 23 )); then
        build_go=1
    fi
fi
if [[ $build_go == 1 ]]; then
    echo "Building Apple Silicon helpers…"
    for helper in circle relay; do
        CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false \
            -o "$helpers/$helper" "./cmd/$helper"
    done
else
    echo "Verifying bundled Apple Silicon helpers…"
    /usr/bin/shasum -a 256 -c prebuilt/SHA256SUMS
    python3 -B tools/release.py check --prebuilt
    for helper in circle relay; do
        [[ -s "prebuilt/$helper" ]] || {
            echo "Missing prebuilt/$helper. Install Go 1.23 or newer and rebuild from source." >&2
            exit 1
        }
        install -m 755 "prebuilt/$helper" "$helpers/$helper"
    done
fi
for helper in circle relay; do
    xcrun lipo "$helpers/$helper" -verify_arch arm64
done

echo "Building Circle for macOS 14 and later…"
cp Mac/Info.plist "$contents/Info.plist"
plutil -lint "$contents/Info.plist"
cp Mac/Bridge.js docs/THIRD_PARTY_NOTICES.txt "$resources/"
cp -R web Extension "$resources/"
mkdir -p "$stage/Circle.iconset"
xcrun --sdk macosx swiftc -swift-version 5 -sdk "$sdk" Mac/IconMaker.swift -o "$stage/MakeIcon"
"$stage/MakeIcon" "$stage/Circle.iconset"
iconutil -c icns -o "$resources/Circle.icns" "$stage/Circle.iconset"

xcrun --sdk macosx clang -isysroot "$sdk" -target arm64-apple-macosx14.0 -fobjc-arc -fblocks -O2 \
    -c Mac/Standalone/CircleSpeech.m -o "$stage/CircleSpeech.o"
xcrun --sdk macosx swiftc -swift-version 5 -sdk "$sdk" -target arm64-apple-macosx14.0 \
    -import-objc-header Mac/Standalone/CircleSpeech.h "$stage/CircleSpeech.o" -framework Speech -framework AVFoundation \
    -parse-as-library -O -module-name Circle -framework AppKit -framework SwiftUI \
    -framework ServiceManagement -framework WebKit -framework UserNotifications \
    Mac/App.swift Mac/Browser.swift Mac/Helper.swift -o "$contents/MacOS/Circle"

if [[ -d "$sdk/System/Library/Frameworks/FoundationModels.framework" ]]; then
    xcrun --sdk macosx swiftc -swift-version 5 -sdk "$sdk" -target arm64-apple-macosx14.0 -parse-as-library -O Mac/BrowserChoice.swift -o "$helpers/choice"
fi
identity="${CIRCLE_SIGN_IDENTITY:--}"
flags=(--force --sign "$identity" --options runtime)
if [[ "$identity" == "-" ]]; then
    flags+=(--timestamp=none)
else
    flags+=(--timestamp)
fi
if [[ -x "$helpers/choice" ]]; then
    codesign "${flags[@]}" --identifier com.circle.desktop.choice "$helpers/choice"
fi
codesign "${flags[@]}" --identifier com.circle.desktop.agent "$helpers/circle"
codesign "${flags[@]}" --identifier com.circle.desktop.relay "$helpers/relay"
codesign "${flags[@]}" --entitlements Mac/Standalone/Circle.entitlements "$app"
codesign --verify --deep --strict --verbose=2 "$app"
python3 -B tools/release.py check --app "$app"
python3 -B tools/release.py extension "$stage"
archive="Circle-Bridge-$(python3 -B tools/release.py version).zip"
python3 -B tools/release.py check --app "$app" --archive "$stage/$archive"

# Replace only a prior build of this bundle. Keep it until the new one verifies.
if [[ -e "$dest" ]]; then
    oldID="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$dest/Contents/Info.plist" 2>/dev/null || true)"
    if [[ "$oldID" != com.circle.desktop || -L "$dest" ]]; then
        echo "A different item already exists at $dest. Preserve it and choose a new project folder." >&2
        exit 1
    fi
    mv "$dest" "$stage/previous.app"
fi
mv "$app" "$dest"
mv "$stage/$archive" "$root/dist/$archive"
echo "Built $dest and $root/dist/$archive"
if [[ "${1:-}" == "--run" ]]; then
    open "$dest"
fi
