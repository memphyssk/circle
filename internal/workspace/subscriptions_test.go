package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/editor"
)

// Fetch only public feeds. Never pair a browser or enable an external writer.
// This uses a local copy of the workspace service and a fresh encrypted volume.
func TestHostedPublicSubscriptions(t *testing.T) {
	if os.Getenv("CIRCLE_TEST_PUBLIC_FEEDS") != "1" {
		t.Skip("set CIRCLE_TEST_PUBLIC_FEEDS=1 to fetch public YouTube, Substack and podcast feeds")
	}
	dir := t.TempDir()
	open := func() (*wire, *Server, func()) {
		t.Helper()
		s, db := testServer(t, dir)
		s.engine.ConfigureFixtureWriter()
		h := httptest.NewServer(s)
		w := dialTest(t, h.URL)
		return w, s, func() { closeTest(t, w, h, s, db) }
	}
	w, _, shutdown := open()
	defer func() {
		if shutdown != nil {
			shutdown()
		}
	}()
	type record struct {
		ID, Kind, Issue string
		Count           int
	}
	type view struct {
		Live    bool
		Jobs    []string
		Cards   []app.Card
		Sources struct{ Records []record }
	}
	idle := func() view {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			var v view
			if err := json.Unmarshal(rpc(t, w, "state", app.Params{}), &v); err != nil {
				t.Fatal(err)
			}
			ready := true
			for _, card := range v.Cards {
				if card.Kind == "post" && card.GiphyQuery != "" && card.GiphyID == "" {
					ready = false
				}
			}
			if len(v.Jobs) == 0 && ready {
				return v
			}
			time.Sleep(120 * time.Millisecond)
		}
		t.Fatal("job did not finish")
		return view{}
	}
	if !idle().Live {
		rpc(t, w, "workspace", app.Params{})
	}
	if v := idle(); !v.Live || len(v.Cards)+len(v.Sources.Records) != 0 {
		t.Fatal("expected an empty personal workspace")
	}
	feeds := map[string]string{
		"YouTube":  "UC_x5XG1OV2P6uZZ5FSM9Ttw",
		"Substack": "https://pragmaticengineer.substack.com",
		"Podcast":  "https://feeds.npr.org/510289/podcast.xml",
	}
	for kind, url := range feeds {
		rpc(t, w, "sourcesSubscribe", app.Params{Live: true, Kind: kind, URL: url})
	}
	rpc(t, w, "sourcesRefresh", app.Params{Live: true, Kind: "new"})
	v := idle()
	if len(v.Sources.Records) != len(feeds) || len(v.Cards) != 0 {
		t.Fatal("unexpected subscription or draft count")
	}
	saved := map[string]json.RawMessage{}
	type draft struct {
		source string
		x      bool
	}
	expected := map[string]draft{}
	for _, r := range v.Sources.Records {
		if r.Issue != "" || r.Count < 1 || r.Count > 20 || feeds[r.Kind] == "" {
			t.Fatal("unreadable feed", r.Kind, r.Issue)
		}
		delete(feeds, r.Kind)
		raw := rpc(t, w, "sourcesShow", app.Params{Live: true, ID: r.ID})
		saved[r.ID] = raw
		var f struct{ Items []editor.Story }
		if err := json.Unmarshal(raw, &f); err != nil || len(f.Items) != r.Count {
			t.Fatal("wrong feed details", r.Kind, err)
		}
		t.Log(r.Kind, r.Count)
		story := f.Items[0]
		network := "x"
		if r.Kind == "Podcast" {
			network = "linkedin"
		}
		expected[story.URL] = draft{story.Source, network == "x"}
		rpc(t, w, "generate", app.Params{Live: true, Network: network, URL: story.URL, Title: story.Title, Source: story.Source, Summary: story.Summary})
		if len(idle().Cards) != len(expected) {
			t.Fatal("missing review card", r.Kind)
		}
	}
	snapshot := func() map[string]string {
		t.Helper()
		state := idle()
		if len(state.Cards) != len(expected) || len(state.Sources.Records) != len(saved) {
			t.Fatal("missing saved feed or draft")
		}
		for _, r := range state.Sources.Records {
			if !bytes.Equal(saved[r.ID], rpc(t, w, "sourcesShow", app.Params{Live: true, ID: r.ID})) {
				t.Fatal("feed changed", r.Kind)
			}
		}
		result := map[string]string{}
		for _, c := range state.Cards {
			want, found := expected[c.URL]
			if !found || (c.Network == "x") != want.x || c.Kind != "post" || c.Status != "review" ||
				c.Source == "" || c.Source != want.source || c.Body == "" || c.Alt == "" ||
				strings.Count(c.Comment, c.URL) != 1 || strings.Contains(c.Body, c.URL) ||
				(want.x && c.Comment != c.URL) {
				t.Fatal("incorrect source or draft")
			}
			if c.GiphyID == "" || !c.GiphyChecked {
				t.Fatal("missing automatic GIPHY selection")
			}
			var preview []byte
			if c.Publish != nil {
				if c.Publish.Kind != "video" || len(c.Publish.Assets) != 1 {
					t.Fatal("unexpected media")
				}
				var enc string
				raw := rpc(t, w, "mediaRead", app.Params{Live: true, ID: c.ID, Rev: c.Rev})
				if err := json.Unmarshal(raw, &enc); err != nil {
					t.Fatal(err)
				}
				media, err := base64.StdEncoding.Strict().DecodeString(enc)
				sum := sha256.Sum256(media)
				if err != nil || len(media) < 12 || string(media[4:8]) != "ftyp" || hex.EncodeToString(sum[:]) != c.Publish.Assets[0].Hash {
					t.Fatal("invalid GIPHY clip or changed preview")
				}
				preview = sum[:]
			} else {
				preview = rpc(t, w, "image", app.Params{Live: true, ID: c.ID, Rev: c.Rev})
				if !bytes.HasPrefix(preview, []byte(`"data:image/png;base64,iVBOR`)) {
					t.Fatal("no preview")
				}
			}
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			result[c.URL] = string(data) + string(preview)
		}
		if len(result) != len(expected) {
			t.Fatal("duplicate source")
		}
		return result
	}
	first := snapshot()
	stop := shutdown
	shutdown = nil
	stop()
	w, _, shutdown = open()
	for link, content := range snapshot() {
		if first[link] != content {
			t.Fatal("review card changed after restart")
		}
	}
}
