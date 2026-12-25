package creative

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/circle/internal/meme"
)

func TestMuseDirectionForEstimateAndSubmission(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "Library/Application Support/Circle/Tools")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const stub = `#!/bin/sh
set -eu
test "$1" = generate
test "$3" = muse_video_2_0
operation=$2
while [ "$1" != --prompt ]; do shift; done
printf '%s\n' "$2" >> "$HOME/prompts"
case "$operation" in
  cost) echo '{"credits":6}' ;;
  create) echo '["aaaabbbb-cccc-4ddd-eeee-000000000001"]' ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "higgsfield"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	for _, unknown := range []string{"", "unknown"} {
		if _, err := Estimate(context.Background(), "A generic desk scene.", "6", unknown); err == nil {
			t.Fatal("unmatched reference reached creator")
		}
	}
	ref, _ := meme.Find("office")
	for _, scene := range []string{"A meeting ends and the same group walks back in.", "A toy robot signs the same form twice.", strings.Repeat("x", meme.SceneLimit)} {
		for _, amount := range []string{"", "6"} {
			if _, err := Estimate(context.Background(), scene, amount, ref.ID); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(home, "prompts")
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != strings.Repeat(musePrompt(scene, ref)+"\n", 3) {
			t.Fatalf("estimate, price recheck and generation should agree, got %q, err %v", raw, err)
		}
		for _, part := range []string{scene, "live-action meme", "dry sarcasm", "mockumentary", ref.Direction, ref.ShotPlan(), "cartoons", "CGI", "without a caption", "visible goal and obstacle", "final second"} {
			if !strings.Contains(musePrompt(scene, ref), part) {
				t.Errorf("missing %q", part)
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReferenceShotPlans(t *testing.T) {
	seen := map[string]string{}
	for _, r := range meme.All() {
		scene := "A public process creates duplicate work."
		prompt := musePrompt(scene, r)
		if strings.Contains(prompt, r.Name) || strings.Count(prompt, scene) != 1 {
			t.Errorf("incorrect scene or reference title exposed in %s", r.ID)
		}
		if last := seen[r.ShotPlan()]; last != "" {
			t.Errorf("repeated staging for %s and %s", r.ID, last)
		}
		seen[r.ShotPlan()] = r.ID
		for _, beat := range []string{"0–2s. ", "2–4s. ", "4–6s. "} {
			i := strings.Index(prompt, beat)
			if i < 0 || strings.Count(prompt, beat) != 1 || strings.HasPrefix(prompt[i+len(beat):], " ") {
				t.Errorf("missing or repeated %s beat in %s", beat, r.ID)
			}
		}
	}
	if _, err := Estimate(context.Background(), strings.Repeat("x", meme.SceneLimit+1), "", "office"); err == nil {
		t.Error("overlong scene accepted")
	}
}
