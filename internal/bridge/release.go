package bridge

import (
	_ "embed"
	"encoding/json"
	"slices"
)

// Both helpers carry the same release record. tools/release.py checks it in
// the actual binaries so an old prebuilt helper cannot slip into a new app.
//
//go:embed release.json
var releaseRecord string

type releaseInfo struct {
	Version         string
	Build           int
	PreviousBridges []string
}

var release = func() releaseInfo {
	var r releaseInfo
	if json.Unmarshal([]byte(releaseRecord), &r) != nil || r.Version == "" || r.Build < 1 {
		panic("invalid Circle release record")
	}
	return r
}()

// TabVersion is the shared Circle and Bridge version required for agent jobs.
var TabVersion = release.Version

// Only previously shipped bridges can negotiate the older tab protocol.
func HasTabs(version string) bool {
	return version == TabVersion || slices.Contains(release.PreviousBridges, version)
}
