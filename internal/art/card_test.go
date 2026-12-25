package art

import (
	"bytes"
	"image/png"
	"testing"
)

func TestRender(t *testing.T) {
	b := Render("Peer reviewed.", "By the same bot.")
	im, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || im.Width != 1320 || im.Height != 640 {
		t.Fatal(im, e)
	}
}
