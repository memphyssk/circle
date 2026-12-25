package art

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestLocalIllustrations(t *testing.T) {
	examples := []struct {
		title, punch, marker string
		scene                scene
	}{
		{"Peer reviewed.", "By the same bot.", "robot", robot},
		{"Time for questions", "We have fourteen seconds.", "clock", clock},
		{"Full ownership", "Just get five signatures first.", "printer", printer},
		{"Free trial", "Your Tuesday sold separately.", "banknote", money},
		{"Works for everyone", "Mouse required.", "mouse", mouse},
	}
	for _, ex := range examples {
		t.Run(ex.title, func(t *testing.T) {
			s := sceneFor(ex.title, ex.punch)
			if s != ex.scene {
				t.Fatal("incorrect visual", s)
			}
			data := Render(ex.title, ex.punch)
			im, err := png.Decode(bytes.NewReader(data))
			if err != nil || im.Bounds().Dx() != 1320 || im.Bounds().Dy() != 640 {
				t.Fatalf("bad bitmap %v", err)
			}
			alt := Alt(ex.title, ex.punch)
			for _, word := range []string{ex.marker, ex.title, ex.punch} {
				if !strings.Contains(alt, word) {
					t.Fatal("alt description incomplete", alt)
				}
			}
		})
	}
}
