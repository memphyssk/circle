# Circle standalone launcher

The Apple Silicon disk image uses the Objective-C AppKit and WebKit host in this folder. It reuses the same macOS helpers, Bridge.js, packaged web files, application identifier, storage location and Chrome extension as the Swift source distribution. It does not depend on a local compiler at runtime. Both builds share the native Apple Speech recorder in CircleSpeech.m and CircleSpeech.h.

For maintainers, the packaging scripts were run in a disposable Linux workspace. Tool paths in these scripts are relative to that workspace. The source files here preserve the launcher used for this release. The temporary toolchain, linker, certificates and test runtimes are not distributed.

- The temporary macos folder holds the launcher, compile.sh, link.sh, stage.sh, icon.py, verify_loads.py and audit.py. It sits two directories below the project parent. The build used Zig 0.14.1 Clang for macOS 14 arm64, the macOS 14.5 SDK headers and linker stubs, LLVM ld64.lld 19, LIEF and objc2 framework declarations for selector checking. Set SDKROOT to the SDK root. The SDK is a build dependency and is excluded from the image. The icon compiler uses Cairo and librsvg to reproduce the original app icon from its geometry.
- The adjacent sign folder uses rcodesign 0.29.0, sign.sh, Circle.entitlements and verify.py to apply local ad hoc signatures, check code pages and verify each resource. The launcher alone gets the microphone entitlement. This process does not establish an Apple Developer ID or notarization.
- The adjacent dmg folder holds build-image.py, ds_store, libdmg-hfsplus, HFS+ filesystem tools and 7-Zip. The builder checks the image trailer and partition map, HFS+ data, Finder layout, application file hashes, Unix permissions and Applications link.
- The extracted app resources were exercised in Chromium and Linux WebKit using Bridge.js and a simulated native message channel to the real engine built for Linux. Native launch, Gatekeeper, Keychain, microphone access, speech transcription and Chrome native messaging still require an Apple Silicon Mac.

## Preventing a repeat of the 0.10.0 startup failure

The old launcher requested the wrong install names for AppKit and Foundation. Build against the framework definitions in the SDK. No hand-written library stubs are used. The SDK supplies the Objective-C object layouts and callback declarations. Treat compiler warnings as errors.

After signing and again after extraction, run the load check with the app and optional standalone extension ZIP. It checks every library path, the imported symbols, the first application-owned instance variables and byte equality of the extension files. It fails on build 10 and passes on build 11.

```sh
version="$(python3 ../../Circle/tools/release.py version)"
python3 verify_loads.py /path/to/Circle.app "/path/to/Circle-Bridge-$version.zip"
```

Circle and Circle Bridge use a [shared release record](../../docs/Releases.md). Both launchers compare the extension manifest to the app version before staging the extension folder. The 0.11.0 extension adds tab controls. The Mac app can still use the 0.10.0 bridge for previously supported operations. Both launchers use Google Chrome for the initial Connect command and restrict it to the LinkedIn and X home feeds.

## Workspace readiness in 0.10.2

Circle starts a read-only workspace request in the native window as soon as the agent starts. The host waits for both the bundled page and the reply before it delivers the first snapshot. WebKit receives data as a JSON string argument. If the push is interrupted, the page can request the cached snapshot after 1.5 seconds. The retry button only retrieves this snapshot. Neither path retries outgoing actions. The frame reader accepts partial and short messages without waiting for the producer to disconnect.

If the desktop does not confirm the first render after 25 seconds, the app stops its helper and offers to retry or quit. Diagnostic codes contain no account data. A1 means the agent has not answered. A2 indicates a delayed state response. A3 indicates an unreadable reply. W1 and W2 refer to the page and scripts. W3 and W4 refer to rendering and confirmation. Check for an outstanding Keychain prompt before retrying. Keep the existing database and key together.

The workspace_boot.py test covers duplicate startup events, deferred delivery, visible errors, a stalled request, retry and late responses. A Linux WebKit run also exercised the registered circle-local URL scheme, real local helper with an isolated workspace, and script message replies. Native macOS validation is still required.
