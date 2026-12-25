package app

import (
	"bytes"
	"encoding/base64"
	"github.com/local/circle/internal/editor"
	"image"
	"image/png"
	"testing"
)

func TestNapkinDraft(t *testing.T) {
	for _, net := range []string{"", "x"} {
		r := newXReaderFixture(t)
		b := &r.st.Real
		b.Last["day"] = r.clock.UnixMilli()
		c := editor.Concept{Kind: "napkin", Title: "Price", Setup: "Mug $9", Turn: "Save $2", Payoff: "$7 more", Query: "Draw a mug"}
		s := conceptSession{ID: id(), Network: net, Topic: "Free delivery", CreativeRound: editor.CreativeRound{Ideas: []editor.Concept{c}, Tension: "What would you pay for free delivery?", Pick: 1, Reviews: []editor.Judgment{{Decision: "keep", Reason: "Useful."}}}}
		b.Formats.remember(s)
		p := Params{ID: s.ID, Text: c.NapkinCopy(), Kind: c.Query, Data: "1.25", Live: true}
		r.reject(t, "formatNapkinBegin", p)
		p.Allow = true
		x, e := r.Handle("formatNapkinBegin", p)
		if e != nil {
			t.Fatal(e)
		}
		r.reject(t, "formatNapkinBegin", p)
		p = Params{Live: true, ID: x.(string), Rev: 1, OtherID: s.ID, Text: "aaaabbbb-cccc-4ddd-eeee-000000000001"}
		r.reject(t, "formatQueue", p)
		r.do(t, "formatNapkinJob", p)
		r.reject(t, "formatNapkinJob", p)
		st, e := r.Handle("formatNapkinStart", p)
		if e != nil {
			t.Fatal(e)
		}
		p.OtherID = st.(string)
		var buf bytes.Buffer
		if e = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1024, 1024))); e != nil {
			t.Fatal(e)
		}
		p.Data = base64.StdEncoding.EncodeToString(buf.Bytes())
		r.do(t, "formatNapkinChunk", p)
		p.At = int64(buf.Len())
		r.do(t, "formatNapkinFinish", p)
		r.reject(t, "formatNapkinFinish", p)
		if len(b.formatState(r.clock).Items[0].SketchPNG) != 0 || len(b.Cards) != 0 {
			t.Fatal("unexpected preview or queue")
		}
		p = Params{ID: p.ID, Live: true, Rev: 2}
		r.do(t, "formatQueue", p)
		it := b.formatItem(p.ID)
		p.Format.Draft = it.Draft
		p.Format.Draft.Body = "How much would you really spend on this mug?"
		r.do(t, "formatSave", p)
		card := b.card(it.CardID)
		if card == nil || card.Status != "review" || card.Manual || card.Publish != nil || !bytes.Equal(card.Image, buf.Bytes()) || b.allowFormat(*card, r.clock) != nil {
			t.Fatal("lost reviewed image")
		}
	}
}
