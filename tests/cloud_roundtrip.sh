#!/bin/bash
set -euo pipefail
# Extract the Mac source and Circle Cloud archives side by side. Run with Go 1.23+
# on Linux. Only a temporary copy is changed, with no live credentials or HTTP.
cd "$(dirname "$0")/../.."
export TMPDIR="${TMPDIR:-/tmp}"
work=$(mktemp -d "$TMPDIR/cloudcopy.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
cp -R Circle/{go.mod,go.sum,internal} "$work/"
mkdir "$work/internal/service16"
for f in CircleCloud/*.go; do
  case "$f" in *_test.go) continue;; esac
  sed 's/^package main$/package service16/' "$f" > "$work/internal/service16/$(basename "$f")"
done
cat > "$work/internal/service16/testhook.go" <<'GOCODE'
package service16
import("io";"net/http")
func ForTest(dir,report,backup string,out io.Writer)(http.Handler,func(),error) {
 s,err:=newService(dir,report,backup,out)
 if err!=nil{return nil,nil,err}
 return s,s.close,nil
}
GOCODE
cp Circle/tests/cloud_roundtrip.go.txt "$work/internal/app/cloud_roundtrip_test.go"
cd "$work"
go test -count=1 -race -v -run '^TestServiceRoundTrip16$' ./internal/app
