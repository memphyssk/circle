#!/bin/bash
set -euo pipefail
export ZIG_GLOBAL_CACHE_DIR=$PWD/cache ZIG_LOCAL_CACHE_DIR=$PWD/cache-local
sdk="${SDKROOT:-$PWD/validate/MacOSX14.5.sdk}"
for name in AgentPipe CircleSpeech Circle; do
  cross/ziglang/zig cc -target aarch64-macos.14.0 -fobjc-arc -fblocks -O2 -Wall -Wextra -Werror -Wno-unused-parameter -Wno-undeclared-selector -g0 \
    -isysroot "$sdk" -nostdinc -isystem "$PWD/cross/ziglang/lib/include" -isystem "$sdk/usr/include" -iframework "$sdk/System/Library/Frameworks" \
    -c "$name.m" -o "$name.o"
done
