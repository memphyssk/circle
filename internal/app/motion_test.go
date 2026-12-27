package app

import (
	"bytes"
	"encoding/base64"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"testing"
)

func TestReviewedClipTransport(t *testing.T) {
	skipLegacyContract(t)
	for _, net := range []string{"", "x"} {
		for _, provider := range []string{"giphy", "muse", "screen"} {
			t.Run(strategyNetwork(net)+"/"+provider, func(t *testing.T) {
				r := newXReaderFixture(t)
				r.Hello.Version = bridge.TabVersion
				b := &r.st.Real
				b.Last["day"] = r.clock.UnixMilli()
				kind := "meme"
				if provider == "muse" {
					kind = "video"
				}
				raw := publicationFixture(t, "video", 0).Assets[0].Data
				id, e := r.Handle("formatMake", Params{Live: true, Kind: kind, Network: net, Format: formatParams{Topic: "Designing a clearer workflow"}})
				if e != nil {
					t.Fatal(e)
				}
				p := Params{ID: id.(string), Rev: 1, Live: true}
				ref := "AbC123"
				if provider == "screen" {
					ref = idForTestScreen(b.formatItem(p.ID))
				}
				if provider == "muse" {
					ref = "aaaabbbb-cccc-4ddd-eeee-000000000001"
					p.Text = "A weary coworker looks at the camera."
					p.Data = "6"
					r.reject(t, "formatMuseBegin", p)
					p.Allow = true
					r.reject(t, "formatMuseBegin", p)
					p.Kind, p.Feedback = "office", "A tiny change adds more paperwork."
					r.reject(t, "formatMuseBegin", p) // No writer in this transport fixture.
					// Exercise the reservation and transport below the critic boundary.
					r.mu.Lock()
					ticket, e := r.museCommand("formatMuseBegin", p, r.now())
					r.mu.Unlock()
					if e != nil {
						t.Fatal(e)
					}
					r.reject(t, "formatMuseBegin", p)
					p.Text = ref
					p.OtherID = ticket.(string)
					r.do(t, "formatMuseJob", p)
					r.reject(t, "formatMuseJob", p)
				}
				up, e := r.Handle("mediaClipStart", p)
				if e != nil {
					t.Fatal(e)
				}
				p.OtherID = up.(string)
				for at := 0; at < len(raw); {
					end := min(at+(384<<10), len(raw))
					p.At = int64(at)
					p.Data = base64.StdEncoding.EncodeToString(raw[at:end])
					r.do(t, "mediaClipChunk", p)
					at = end
				}
				p.At = int64(len(raw))
				p.Data = ref
				p.Text = "The robot looks up at a pile of paper."
				p.Kind = provider
				r.do(t, "mediaClipFinish", p)
				r.reject(t, "mediaClipFinish", p)
				r.st.Settings.AIKey = "fixture-key"
				for _, n := range []string{"x", "linkedin"} {
					run := r.st.Real.profileRun(n)
					run.Account = r.st.Settings.ownerID(n).profile
					run.Installation = fixtureInstall
					run.Attempt, run.Scanned = r.clock.UnixMilli(), r.clock.UnixMilli()
					run.AttemptVersion = bridge.TabVersion
				}
				c := publicationState(t, r, "review", 0)
				if c.Publish == nil || c.Manual || c.Publish.Kind != "video" || !bytes.Equal(c.Publish.Assets[0].Data, raw) {
					t.Fatal("clip missing")
				}
				if err := b.guardPackage(c, r.clock); err != nil {
					t.Fatal(err)
				}
				saved := b.formatItem(p.ID)
				p.Rev = saved.Rev
				p.Format.Draft = saved.Draft
				p.Format.Draft.Body = "What would you test after the first customer signed up?"
				r.do(t, "formatSave", p)
				r.reject(t, "approve", Params{ID: c.ID, Rev: c.Rev, Live: true})
				c = publicationState(t, r, "review", 0)
				if c.Publish == nil || c.Publish.Assets[0].Hash != digest(raw) {
					t.Fatal("clip lost on revision")
				}
				if net == "" {
					r.transform = func(cmd Object, out *Reply) { out.Account = fixtureAccount; out.URL = fixturePost }
				}
				r.do(t, "approve", Params{ID: c.ID, Rev: c.Rev, Live: true})
				chunks := (len(raw) + (384 << 10) - 1) / (384 << 10)
				publicationState(t, r, "confirmed", chunks+1)
				if r.frames[chunks].Object["imageSHA256"] != digest(raw) {
					t.Fatal("different video sent")
				}
			})
		}
	}
}

func idForTestScreen(it *formatItem) string {
	it.Concepts = &conceptSession{ID: id(), CreativeRound: editor.CreativeRound{
		Ideas: []editor.Concept{{Kind: "chat"}}, Reviews: []editor.Judgment{{Decision: "keep"}}, Pick: 1,
	}}
	return it.Concepts.ID
}
