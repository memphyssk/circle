package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"testing"
)

func TestGiphyBoundResult(t *testing.T) {
	from, _ := http.NewRequest("GET", "https://giphy.com/gifs/AbC123", nil)
	for address, allowed := range map[string]bool{
		"https://giphy.com/gifs/slow-clap-AbC123":     true,
		"https://giphy.com/gifs/slow-clap-wrong":      false,
		"https://other.example/gifs/slow-clap-AbC123": false,
		"https://giphy.com/gifs/x/y-AbC123":           false,
	} {
		to, _ := http.NewRequest("GET", address, nil)
		if (canonicalPage(to, []*http.Request{from}) == nil) != allowed {
			t.Fatal(address)
		}
	}
	card := `<a data-giphy-id="AbC123" data-giphy-is-sticker="0" href="https://giphy.com/gifs/flop-AbC123"><picture><source srcset="https://media3.giphy.com/media/v1.token/AbC123/giphy.webp?x=1"><img alt="Happy dancing"></picture></a>`
	results := matches(card + card)
	if len(results) != 1 || results[0].Title != "Happy dancing" {
		t.Fatal(results)
	}
	for _, bad := range []string{"https://media.giphy.com.evil.example/media/AbC123/giphy.mp4", "https://user@media.giphy.com/media/AbC123/giphy.mp4", "https://media.giphy.com/media/Other/giphy.mp4", "file:///tmp/AbC123/giphy.mp4"} {
		if safeMedia(bad, "AbC123", "mp4") {
			t.Fatal("unbound source accepted")
		}
	}
	if _, e := Search(context.Background(), "a@b.com"); e == nil {
		t.Fatal("sent a private address")
	}
}
func TestLiveGiphy(t *testing.T) {
	if os.Getenv("CIRCLE_LIVE_GIPHY") != "1" {
		t.Skip("requires public GIPHY access")
	}
	ctx := context.Background()
	results, err := Search(ctx, "office eye roll")
	if err != nil {
		t.Fatal(err)
	}
	previews := 0
	for _, m := range results {
		if m.Preview != "" {
			previews++
		}
	}
	if previews == 0 {
		t.Fatal("empty previews")
	}
	clip, err := Clip(ctx, results[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(len(results), "matches", previews, "decoded WebP headers", len(clip), "encoded MP4 bytes")
}

func TestCreatorGuard(t *testing.T) {
	for _, method := range []string{"museCreate", "giphySearch", "giphyClip", "museEstimate", "museStatus"} {
		if !Local(method) {
			t.Fatal(method)
		}
		if _, err := Call(context.Background(), method, false, true, "subject", "6", "office"); err == nil {
			t.Fatal("demo call")
		}
	}
	if _, e := Call(context.Background(), "museCreate", true, false, "subject", "6", "office"); e == nil {
		t.Fatal("missing explicit generation action")
	}
	if _, e := Status(context.Background(), "--help"); e == nil {
		t.Fatal("invalid job ID")
	}
}
func TestLiveMuseRead(t *testing.T) {
	id := os.Getenv("CIRCLE_LIVE_MUSE_ID")
	if id == "" {
		t.Skip("requires existing creator job")
	}
	ctx := context.Background()
	cost, e := Estimate(ctx, "A brass clock ticks on a desk.", "", "office")
	if e != nil {
		t.Fatal(e)
	}
	result, err := Status(ctx, id)
	if err != nil || result.Status != "ready" {
		t.Fatal(result.Status, err)
	}
	raw, err := base64.StdEncoding.DecodeString(result.Video)
	if err != nil || !bytes.Contains(raw, []byte("moov")) || !bytes.Contains(raw, []byte("mdat")) {
		t.Fatal("invalid bytes")
	}
	t.Log("credit estimate", cost, "video bytes", len(raw))
	if out := os.Getenv("CIRCLE_MOVIE_OUT"); out != "" {
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
