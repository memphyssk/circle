package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

func newWatchFixture(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.Hello.Version = bridge.TabVersion
	r.loadFeed()
	for i, profile := range []string{
		xBase + "north", xBase + "south", xBase + "west",
		li + "in/east/", li + "in/central/",
	} {
		for j := 0; j < 2; j++ {
			raw := fmt.Sprint(900000 + i*2 + j)
			row := aggregateFixture(r.clock, raw, profile, time.Hour, "Renewable energy")
			row.Owner = r.st.Settings.ownerID(row.Site).profile
			row.Extra = &feedExtra{}
			row.Updated = row.Seen
			if row.Site == "linkedin" {
				row.URL = li + "feed/update/urn:li:activity:" + raw + "/"
			}
			r.feed.posts[feedKey(row.Site, row.Owner, row.URL)] = &row
		}
	}
	r.transform = func(cmd Object, resp *Reply) {
		if cmd["type"] != "read" || cmd["source"] != "profile" {
			t.Fatalf("unexpected command: %v", cmd)
		}
		resp.Status = "ok"
		resp.Account = cmd["account"].(string)
		profile := cmd["url"].(string)
		raw := fmt.Sprint(910000 + len(r.frames))
		o := aggregateFixture(r.clock, raw, profile, 15*time.Minute).Observation
		if strings.HasPrefix(profile, li) {
			o.URL = li + "feed/update/urn:li:activity:" + raw + "/"
		}
		resp.Items = []Observation{o}
	}
	return r
}

func TestFeedWatchRotation(t *testing.T) {
	r := newWatchFixture(t)
	ctx := context.Background()
	r.watchFeed(ctx)
	r.watchFeed(ctx)
	if len(r.frames) != 3 {
		t.Fatalf("same-day reads: %v", r.frames)
	}
	seen := map[string]bool{}
	for _, f := range r.frames {
		target := f.Object["url"].(string)
		if seen[target] {
			t.Fatalf("duplicate profile: %s", target)
		}
		seen[target] = true
	}
	var saved State
	if err := r.store.Load(&saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Real.Items) != 3 {
		t.Fatalf("profile posts not ingested: %v", saved.Real.Items)
	}
	for _, p := range saved.Real.People {
		if p.Star {
			t.Fatal("watch created a star")
		}
	}
	used := 0
	for key := range saved.Real.Last {
		if strings.HasPrefix(key, feedWatchPrefix) {
			used++
		}
	}
	if used != 3 {
		t.Fatalf("watch budget not durable: %v", saved.Real.Last)
	}
	r.clock = r.clock.AddDate(0, 0, 1)
	r.watchFeed(ctx)
	if len(r.frames) != 6 {
		t.Fatalf("next-day reads: %v", r.frames)
	}
	for _, f := range r.frames[3:5] {
		target := f.Object["url"].(string)
		if seen[target] {
			t.Errorf("repeat before still-unseen profiles: %s", target)
		}
		seen[target] = true
	}
}

func TestFeedWatchPermit(t *testing.T) {
	skipLegacyContract(t)
	r := newWatchFixture(t)
	ctx := context.Background()
	p, ok := r.reserveFeedWatch(ctx)
	if !ok {
		t.Fatal("could not reserve profile")
	}
	if r.read(ctx, "profile", p.profile) == nil || r.readX(ctx, "profile", xBase+"north") == nil || len(r.frames) != 0 {
		t.Fatal("manual command acquired watch access")
	}
	run, cancel := context.WithCancel(context.WithValue(ctx, feedWatchKey{}, p))
	defer cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	allowed := func() bool { return r.allowFeedWatch(run, p.site, p.profile) }
	if !allowed() || r.allowFeedWatch(run, "other", p.profile) || r.allowFeedWatch(run, p.site, xBase+"else") {
		t.Fatal("target binding failed")
	}
	for _, person := range []Person{{Muted: true}, {Star: true}, {Email: "contact@example.com"}} {
		if p.site == "x" {
			person.XProfile = p.profile
		} else {
			person.Profile = p.profile
		}
		r.st.Real.People = []Person{person}
		if allowed() {
			t.Fatalf("ignored relationship update: %v", person)
		}
	}
	r.st.Real.People = nil
	r.st.Real.Scout.Tracks = map[string]scoutTrack{"skip": {Profile: p.profile, Skip: true}}
	if allowed() {
		t.Fatal("skipped person allowed")
	}
	r.st.Real.Scout.Tracks = nil
	r.st.Real.Cards = []Card{{Status: "approved", At: r.clock.Add(time.Minute).UnixMilli()}}
	if allowed() {
		t.Fatal("overlapped delivery")
	}
	r.st.Real.Cards = nil
	r.st.Settings.FeedDisabled = true
	if allowed() {
		t.Fatal("ignored settings")
	}
	r.st.Settings.FeedDisabled = false
	r.st.Paused = true
	if allowed() {
		t.Fatal("ignored pause")
	}
	r.st.Paused = false
	r.Hello.Installation = "other"
	if allowed() {
		t.Fatal("ignored pairing change")
	}
	r.Hello.Installation = fixtureInstall
	r.clock = r.clock.AddDate(0, 0, 1)
	if allowed() {
		t.Fatal("replayed yesterday's reservation")
	}
	r.clock = r.clock.AddDate(0, 0, -1)
	if !allowed() {
		t.Fatal("unexpected refusal")
	}
	cancel()
	if allowed() {
		t.Fatal("cancelled context accepted")
	}
}

func TestFeedWatchTargetValidation(t *testing.T) {
	r := newWatchFixture(t)
	links := r.st.Real.feedRelationships()
	for _, row := range []Object{
		{"Site": "x", "Profile": xReaderSelf, "Count": 2},
		{"Site": "linkedin", "Profile": fixtureAccount, "Count": 2},
		{"Site": "linkedin", "Profile": li + "in/me/", "Count": 2},
		{"Site": "x", "Profile": xBase + "home", "Count": 2},
		{"Site": "x", "Profile": xBase + "once", "Count": 1},
		{"Site": "x", "Profile": li + "in/peer/", "Count": 3},
		{"Site": "other", "Profile": xReaderPeer, "Count": 3},
	} {
		if _, ok := r.feedWatchTarget(row, links); ok {
			t.Fatalf("invalid target admitted: %v", row)
		}
	}
}

func TestFeedWatchFailedReservation(t *testing.T) {
	r := newWatchFixture(t)
	r.st.Real.Cards = []Card{{Status: "review"}}
	r.store.fail = "review"
	r.watchFeed(context.Background())
	if r.store.failures != 1 || len(r.frames) != 0 {
		t.Fatalf("browser I/O after failed reservation: %v", r.frames)
	}
}

func TestFeedWatchVisibilityRevocation(t *testing.T) {
	r := newWatchFixture(t)
	ctx := context.Background()
	p, ok := r.reserveFeedWatch(ctx)
	if !ok {
		t.Fatal("no watch reserved")
	}
	run := context.WithValue(ctx, feedWatchKey{}, p)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, post := range r.feed.posts {
		if post.Profile == p.profile {
			post.Public = false
			r.feed.dirty = true
			break
		}
	}
	if r.allowFeedWatch(run, p.site, p.profile) {
		t.Fatal("a withdrawn public post still counted toward recurrence")
	}
}
