# Building a matching pair

The shared release record is [internal/bridge/release.json](../internal/bridge/release.json). Both helpers embed it. Settings and diagnostics use the version from the running helper alongside the version Chrome reports from its manifest. The Mac build number increments independently of the shared three-part version.

## Preparing a release

From the Circle source directory, use Python 3.9 or later. Set the next version once, even for an app-only or extension-only change.

```sh
python3 tools/release.py bump "$NEXT_VERSION"
python3 tools/release.py check
python3 tests/release.py
go test ./...
```

Use three decimal components between 0 and 65535, with no leading zeros. The command rejects repeats and downgrades. It updates the shared record, the Mac property list and the Chrome manifest together. It keeps the previous Bridge version in the list of known tab protocols. Full agent operations still require the current Bridge. Commit the three updated files together.

## Building for macOS

Run `bash build-mac.sh` on Apple Silicon with current Apple Command Line Tools and a compatible Go installation. The build places Circle.app and the matching extension ZIP in dist. After a version bump, rebuild the two helpers before distributing the source archive with prebuilt binaries.

```sh
for helper in circle relay; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "prebuilt/$helper" "./cmd/$helper"
done
shasum -a 256 prebuilt/circle prebuilt/relay > prebuilt/SHA256SUMS
python3 tools/release.py check --prebuilt
```

## Checking the standalone build

For the [standalone launcher](../Mac/Standalone/README.md), stage and sign the app, then package the extension and verify both outputs. Repeat the check against the copy extracted from the disk image. Supply APP as the path to Circle.app.

```sh
version="$(python3 tools/release.py version)"
python3 tools/release.py extension dist
python3 tools/release.py check --app "$APP" --archive "dist/Circle-Bridge-$version.zip"
```

Use `Circle-<version>-arm64.dmg`, `Circle-Bridge-<version>.zip` and `Circle-<version>-source.zip` for distribution. The image builder checks the file name against the app and extension. The final pair check compares the app metadata, both embedded helper records and every bundled and archived extension file against source.
