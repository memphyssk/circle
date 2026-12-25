package app

import (
	"encoding/json"
	"fmt"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/liarchive"
	"slices"
	"strings"
	"testing"
	"time"
)

func intelFind(v intelReport, kind string) intelSignal {
	for _, row := range v.Signals {
		if row.Kind == kind {
			return row
		}
	}
	return intelSignal{}
}

func TestIntelDemoAndHandoffs(t *testing.T) {
	r, _ := newApprovalRig(t, false)
	r.st.Demo = demo(r.clock)
	v := r.intelView().(intelReport)
	for _, kind := range []string{"voice", "expert", "bridge", "project", "up", "down", "untapped", "moves", "orggap", "early", "gap"} {
		rec := intelFind(v, kind)
		if rec.ID == "" || len(rec.Proof) == 0 {
			t.Errorf("missing demo evidence for %s", kind)
		}
	}
	offers := r.intelOffers(v)
	if len(offers) == 0 || len(offers) > 8 {
		t.Fatalf("offers %v", offers)
	}
	seen := map[string]bool{}
	for _, o := range offers {
		if o.At <= 0 || o.At > r.clock.UnixMilli() || o.Score < 1 || o.Score > 99 || seen[o.ID] || !slices.ContainsFunc(v.Signals, func(v intelSignal) bool { return v.ID == o.ID }) {
			t.Fatal(o)
		}
		seen[o.ID] = true
	}
	unchanged := r.intelView().(intelReport)
	a, _ := json.Marshal(v)
	b, _ := json.Marshal(unchanged)
	if string(a) != string(b) {
		t.Fatal("signal order changed without a data change")
	}
	s := intelFind(v, "project")
	p := Params{ID: s.ID}
	r.do(t, "intelSnooze", p)
	r.reject(t, "intelSnooze", p)
	if after := r.intelView().(intelReport); after.Snoozed != 1 || intelFind(after, "project").ID != "" {
		t.Fatal("snooze missing")
	}
	r.do(t, "intelReset", Params{})
	if restored := intelFind(r.intelView().(intelReport), "project"); restored.ID != s.ID {
		t.Fatal("signal identity did not survive reset")
	}
	if len(r.frames) != 0 {
		t.Fatal("browsing caused a provider action")
	}
}

func TestIntelEmployerRefresh(t *testing.T) {
	now := time.Now()
	var b Board
	importPeople := func(companies ...string) {
		var rows []liarchive.Connection
		for i, org := range companies {
			rows = append(rows, liarchive.Connection{Profile: fmt.Sprintf("https://www.linkedin.com/in/employee-%d/", i), Name: fmt.Sprintf("Employee %d", i), Company: org})
		}
		next := mergeExport(&b, rows, "").People
		b.trackIntelMoves(next, now)
		b.People = next
	}
	importPeople("Alpha", "Beta", "Northwind, Inc.", "", "Stealth")
	if len(b.Archive.Changes) != 0 {
		t.Fatal("initial import inferred a move")
	}
	importPeople("Northwind", "NORTHWIND LLC", "Northwind", "Northwind", "Northwind")
	importPeople("Northwind", "NORTHWIND LLC", "Northwind", "Northwind", "Northwind")
	if len(b.Archive.Changes) != 2 {
		t.Fatal(b.Archive.Changes)
	}
	moves := intelFind(b.intelReport(now), "moves")
	if len(moves.Proof) != 2 {
		t.Fatal(moves)
	}
	if intelFind(b.intelReport(now.AddDate(0, 0, 181)), "moves").ID != "" {
		t.Fatal("stale employer signal")
	}
	b.People[0].Muted = true
	if intelFind(b.intelReport(now), "moves").ID != "" {
		t.Fatal("muted person contributed")
	}
	b.People[0].Muted = false
	importPeople("Alpha", "Northwind")
	if intelFind(b.intelReport(now), "moves").ID != "" {
		t.Fatal("incorrect destination after later export")
	}
}

func TestIntelConversationCoverage(t *testing.T) {
	now := time.Now()
	b := Board{}
	p := b.person("Sam", "sam@example.org", "")
	for i, d := range []int{0, 0, 1, 2} {
		b.relationEntry("Gmail", fmt.Sprint(i), p.Email, "in", "Keep this private.", "", now.Add(-24*time.Hour*time.Duration(d)))
	}
	if intelFind(b.intelReport(now), "up").ID != "" {
		t.Fatal("new source generated a false trend")
	}
	b.relationEntry("Gmail", "old", p.Email, "in", "Older private topic", "", now.Add(-14*24*time.Hour))
	b.relationEntry("Gmail", "boundary", p.Email, "in", "Should be excluded", "", now.Add(-28*24*time.Hour))
	b.relationEntry("Gmail", "sent", p.Email, "out", "A private message", "", now.Add(-18*24*time.Hour))
	v := b.intelReport(now)
	up := intelFind(v, "up")
	if up.Current != 3 || up.Previous != 1 {
		t.Fatal(up)
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), p.Email) {
		t.Fatal("private details in public analysis")
	}
	b.forgetRelations("Gmail")
	if len(b.intelReport(now).Signals) != 0 {
		t.Fatal("removed interactions survived")
	}
}

func TestIntelPublicBoundaryAndEarlyDiscussion(t *testing.T) {
	now := time.Now()
	b := Board{}
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("Writer %d", i)
		profile := fmt.Sprintf("https://www.linkedin.com/in/writer-%d/", i)
		b.person(name, "", profile)
		b.Items = append(b.Items, Observation{ID: fmt.Sprint(i), Kind: "post", URL: fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:9238234%d/", i), Profile: profile, Public: true, Author: name, Text: "We launched a new accessibility project for WCAG 2.2.", Date: now.Add(-time.Duration(18+i) * time.Hour).Format(time.RFC3339)})
	}
	b.Items = append(b.Items, b.Items[0])
	b.News = []editor.Story{{Title: "Investing in WCAG 2.2 accessibility", URL: "https://example.org/b", Published: now.Add(-time.Hour)}}
	v := b.intelReport(now)
	if v.Posts != 3 || v.Authors != 3 || intelFind(v, "early").ID == "" || intelFind(v, "gap").ID != "" {
		t.Fatal("duplicate, timing or missing personal sample mishandled")
	}
	b.News = append(b.News, editor.Story{Title: "WCAG 2.2 today", URL: "https://example.org/a", Published: now.Add(-22 * time.Hour)})
	if intelFind(b.intelReport(now), "early").ID != "" {
		t.Fatal("ignored earlier reporting")
	}
	b.Items[0].Public = false
	b.Items[3].Date = "missing"
	b.Items[1].Text = "If we launched a new project what would the team say?"
	b.People[2].Muted = true
	v = b.intelReport(now)
	if v.Authors != 1 || v.Excluded != 1 || len(v.Signals) > 0 {
		t.Fatal(v)
	}
}
