package creative

import (
	"context"
	"strings"
	"testing"
)

func TestNapkinStillOnly(t *testing.T) {
	for _, m := range []string{"napkinEstimate", "napkinCreate", "napkinStatus"} {
		if !Local(m) {
			t.Fatal(m)
		}
	}
	words := "Price\nMug $9\nSave $2\n$7 more"
	if s, e := napkinPrompt(words, "Add a mug"); e != nil || !strings.HasSuffix(s, words) {
		t.Fatal(s, e)
	}
	if _, e := Call(context.Background(), "napkinCreate", true, false, words, "1.25", "mug"); e == nil {
		t.Fatal("missing confirmation")
	}
	if _, e := napkinPrompt(words, "https://external.test"); e == nil {
		t.Fatal("accepted link")
	}
	if _, e := squarePNG([]byte("not an image")); e == nil {
		t.Fatal("non-image")
	}
}
