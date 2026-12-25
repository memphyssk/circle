#!/bin/bash
set -euo pipefail
export SDKROOT="${SDKROOT:-$PWD/validate/MacOSX14.5.sdk}"
bash compile.sh
lld/usr/bin/ld64.lld-19 -arch arm64 -platform_version macos 14.0 14.5 -adhoc_codesign -dead_strip -pie -o Circle -syslibroot "$SDKROOT" -lSystem -lobjc -framework Foundation -framework AppKit -framework WebKit -framework ServiceManagement -framework CoreFoundation -framework UserNotifications -framework AVFoundation -framework Speech AgentPipe.o CircleSpeech.o Circle.o
file Circle
python -B audit.py Circle
