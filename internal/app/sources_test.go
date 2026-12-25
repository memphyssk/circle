package app

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

func TestSourceLinksAndPrivacy(t *testing.T) {
	now := time.Now()
	b := Board{People: []Person{{ID: "a", Name: "Ada"}}}
	c := sources.Chat{Messages: []sources.Message{{ID: "m1", Author: "Me", Text: "secret", At: now.UnixMilli()}, {ID: "m2", Author: "Ada", Text: "Thanks!", At: now.Add(-time.Minute).UnixMilli()}}}
	if _, e := b.saveChat("WhatsApp", "Ada", c, now); e != nil {
		t.Fatal(e)
	}
	ch := b.Sources.Chats[0]
	if len(b.sourceInteractions(now)) != 0 {
		t.Fatal("unlinked chat exposed")
	}
	if e := b.linkChat(Params{ID: ch.ID, At: ch.At, Name: "Me", Kind: "owner"}); e != nil {
		t.Fatal(e)
	}
	if e := b.linkChat(Params{ID: ch.ID, At: ch.At, Name: "Ada", OtherID: "a", Kind: "peer"}); e != nil {
		t.Fatal(e)
	}
	if items := b.sourceInteractions(now); len(items) != 2 || !items[0].Outbound || items[1].Outbound {
		t.Fatal(items)
	}
	c.Messages = append(c.Messages, sources.Message{ID: "m3", Author: "Ben", Text: "Me too", At: now.UnixMilli()})
	if _, e := b.saveChat("WhatsApp", "Ada", c, now); e != nil {
		t.Fatal(e)
	}
	if items := b.sourceInteractions(now); len(items) != 1 || items[0].Author != "Ada" {
		t.Fatal(items)
	}
	if e := b.upsertNote(Params{Title: "Notebook", Text: "Personal secret notebook"}, now); e != nil {
		t.Fatal(e)
	}
	if hits := b.matchesSources("SECRET"); len(hits) != 2 {
		t.Fatal(hits)
	}
	b.Sources.Feeds = []sourceFeed{{Items: []editor.Story{{URL: "https://example.org/new", Published: now}, {URL: "https://example.org/old", Published: now.Add(-3 * 24 * time.Hour)}}}}
	if rows := b.sourceStories(now); len(rows) != 1 || rows[0].URL != "https://example.org/new" {
		t.Fatal(rows)
	}
}

func TestSourceUpload(t *testing.T) {
	r, p := newApprovalRig(t, true)
	r.mu.Lock()
	defer r.mu.Unlock()
	id, e := r.sourcesCommand("sourcesBegin", p)
	if e != nil {
		t.Fatal(e)
	}
	p.ID = id.(string)
	p.Rev = 1
	p.Data = base64.StdEncoding.EncodeToString([]byte("private"))
	if _, e = r.sourcesCommand("sourcesPart", p); e == nil {
		t.Fatal("unordered chunk accepted")
	}
	id, e = r.sourcesCommand("sourcesBegin", p)
	if e != nil {
		t.Fatal(e)
	}
	p.ID = id.(string)
	p.Rev = 0
	n, e := r.sourcesCommand("sourcesPart", p)
	if e != nil {
		t.Fatal(e)
	}
	p.Rev = n.(int)
	p.Kind = "Note"
	p.Name = "a.md"
	v, e := r.sourcesCommand("sourcesImport", p)
	if e != nil || v.(Object)["Text"] != "private" {
		t.Fatal(v, e)
	}
	if len(r.st.Real.Sources.Notes) > 0 || r.sourceImport != nil {
		t.Fatal("unconfirmed note retained")
	}
}
