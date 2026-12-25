package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestSharedRelease(t *testing.T) {
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("..", "..", path))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var manifest struct {
		Version     string
		VersionName string `json:"version_name"`
	}
	if err := json.Unmarshal(read("Extension/manifest.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != TabVersion || (manifest.VersionName != "" && manifest.VersionName != TabVersion) {
		t.Fatalf("Bridge version mismatch, run tools/release.py check")
	}
	plist := read("Mac/Info.plist")
	for key, expected := range map[string]string{
		"CFBundleShortVersionString": TabVersion,
		"CFBundleVersion":            strconv.Itoa(release.Build),
	} {
		matches := regexp.MustCompile("<key>"+key+"</key>\\s*<string>([^<]*)</string>").FindAllSubmatch(plist, -1)
		if len(matches) != 1 || string(matches[0][1]) != expected {
			t.Fatalf("Mac %s must equal %s", key, expected)
		}
	}
	if !HasTabs(TabVersion) || !HasTabs("0.24.0") || HasTabs("0.25.0") || HasTabs("0.10.0") || HasTabs("") {
		t.Fatal("unexpected set of compatible tab protocol versions")
	}
}
