package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

const (
	activityOtherPost = li + "feed/update/urn:li:activity:98001011/"
	activityOtherX    = xBase + "other_dev/status/123"
)

// The target and both original authors are unrelated to the paired owner.
// No feed observation, Tier 1 star, prior message or write permission is needed.
func activityReaderRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.Hello.Version = bridge.TabVersion
	r.st.Settings.AIKey = "fixture"
	r.st.Settings.Write, r.st.Settings.XWrite = false, false
	r.st.Real.People = []Person{{ID: "reader", Name: "Jamie", Profile: member, XProfile: xReaderPeer, Note: "private context", Email: "private@example.org"}}
	r.transform = func(cmd Object, resp *Reply) {
		target := cmd["url"].(string)
		profile, account := member, fixtureAccount
		if strings.HasPrefix(target, xBase) {
			profile, account = xReaderPeer, xReaderSelf
		}
		if cmd["type"] != "read" || cmd["source"] != "engagement" || cmd["profile"] != profile || cmd["account"] != account || cmd["installation"] != fixtureInstall || cmd["limit"] != 20 || cmd["since"] != int64(0) {
			t.Fatalf("unbound activity read: %v", cmd)
		}
		raw, _ := json.Marshal(cmd)
		if strings.Contains(string(raw), "private") || cmd["body"] != nil || cmd["approved"] != nil || cmd["feed"] != nil {
			t.Fatal("unexpected data sent to the reader", cmd)
		}
		resp.Account, resp.Status, resp.URL = account, "ok", target
		row := Observation{Author: "Jamie", Profile: profile, Date: r.clock.Add(-48 * time.Hour).Format(time.RFC3339), Public: true, ID: "entry"}
		switch target {
		case member + "recent-activity/comments/":
			row.Kind, row.URL = "reply", originalComment
			row.Text, row.Parent = "Does the timing include disk flushes?", "The first cold read completes in 2 ms."
			unrelated := row
			unrelated.Profile = li + "in/namesake/"
			unrelated.Text = "Wrong author."
			resp.Items = []Observation{unrelated, row}
		case member + "recent-activity/reactions/":
			row.Kind, row.URL, row.Text = "reaction", activityOtherPost, "The data cache accounts for twice the memory."
			// A post returned in the wrong section is not evidence of authorship.
			unrelated := row
			unrelated.Kind, unrelated.URL, unrelated.Text = "post", fixturePost, "Wrong section."
			resp.Items = []Observation{unrelated, row}
		case member + "recent-activity/all/":
			row.Kind, row.URL, row.Text = "post", activityOtherPost, "Profiling memory pressure tomorrow."
			resp.Items = []Observation{row}
		case xReaderPeer + "/with_replies":
			row.Kind, row.URL, row.Text = "reply", xReaderPost, "Can we see performance on a saturated queue?"
			row.Parent = "The new scheduler tops the benchmark."
			repost := row
			repost.ID, repost.Kind, repost.URL, repost.Text = "shared", "repost", activityOtherX, "Another team's compiler benchmarks."
			private := row
			private.ID, private.URL, private.Public, private.Text = "closed", xReaderPost+"1", false, "Do not share."
			resp.Items = []Observation{row, repost, private}
		default:
			t.Fatalf("unexpected route: %s", target)
		}
	}
	return r
}

func TestMemberActivityAcrossThirdPartyConversations(t *testing.T) {
	r := activityReaderRig(t)
	cfg := r.st.Settings
	before, _ := json.Marshal(r.st.Real)
	rows, err := r.memberActivity(context.Background(), cfg, member, "", false)
	if err != nil || len(rows) != 4 || len(r.frames) != 3 {
		t.Fatal(rows, len(r.frames), err)
	}
	want := []string{member + "recent-activity/comments/", member + "recent-activity/reactions/", xReaderPeer + "/with_replies"}
	for i, f := range r.frames {
		if f.Object["url"] != want[i] {
			t.Fatal("unexpected route", f)
		}
	}
	for _, row := range rows {
		if row.Checked != r.clock.UnixMilli() {
			t.Fatal("missing fresh read timestamp", row)
		}
	}
	if rows[0].Kind != "reply" || rows[1].Kind != "reply" {
		t.Fatal("weak signals outranked the person's replies")
	}
	hints := strings.Join(activityHints(rows, 16), "\n")
	for _, part := range []string{"Their own reply", "Does the timing include disk flushes?", "Parent by someone else", "The first cold read", "Can we see performance", "Reposted this, position unknown", "Reacted to this topic, position unknown"} {
		if !strings.Contains(hints, part) {
			t.Errorf("missing %q in %s", part, hints)
		}
	}
	for _, part := range []string{"Wrong", "Do not share", "private", "https://"} {
		if strings.Contains(hints, part) {
			t.Error("unexpected activity context", hints)
		}
	}
	after, _ := json.Marshal(r.st.Real)
	if string(before) != string(after) || r.active != "" || len(r.awaiting) != 0 || r.publisher != nil {
		t.Fatal("reading activity changed the feed, review or delivery state")
	}
}

func TestMemberActivityCacheAndManualRefresh(t *testing.T) {
	r := activityReaderRig(t)
	cfg := r.st.Settings
	call := func(manual bool, exclude string) []activityRow {
		rows, err := r.memberActivity(context.Background(), cfg, xReaderPeer, exclude, manual)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := call(false, "")
	if len(rows) != 4 || len(r.frames) != 3 {
		t.Fatal("missing initial cross-site read")
	}
	it := researchItem{Key: "fixture", Status: "ready"}
	it.attachActivity(rows, cfg)
	r.st.Real.Research.Items = []researchItem{it}
	r.frames = nil
	r.clock = r.clock.Add(activityTTL - time.Millisecond)
	if got := call(false, xReaderPost); len(got) != 3 || len(r.frames) != 0 || slices.ContainsFunc(got, func(row activityRow) bool { return row.URL == xReaderPost }) {
		t.Fatal("repeated scan or current target in history", got)
	}
	r.clock = r.clock.Add(time.Millisecond)
	if got := call(false, ""); len(got) != 4 || len(r.frames) != 3 {
		t.Fatal("expired cache was not refreshed", got)
	}
	it.attachActivity(rows, cfg)
	it.Activity = append([]activityRow(nil), it.Activity...)
	for i := range it.Activity {
		if it.Activity[i].Profile == member {
			it.Activity[i].Checked = r.clock.UnixMilli()
		}
	}
	r.st.Real.Research.Items = []researchItem{it}
	r.frames = nil
	if got := call(false, ""); len(got) != 4 || len(r.frames) != 1 || r.frames[0].Object["url"] != xReaderPeer+"/with_replies" {
		t.Fatal("cache freshness should be per profile", got)
	}
	r.st.Real.Research.Off = true
	r.frames = nil
	if got := call(false, ""); len(got) != 0 || len(r.frames) != 0 {
		t.Fatal("automatic history used while disabled")
	}
	if got := call(true, ""); len(got) != 4 || len(r.frames) != 3 {
		t.Fatal("manual refresh did not bypass the cache", got)
	}
}

func TestMemberActivityNoImplicitAccountJoinAndMixedFallback(t *testing.T) {
	r := activityReaderRig(t)
	r.st.Real.People = append(r.st.Real.People, Person{ID: "other", Name: "Jamie", Profile: li + "in/unrelated/", XProfile: xReaderPeer})
	read := r.transform
	r.transform = func(cmd Object, resp *Reply) {
		read(cmd, resp)
		if cmd["url"] == member+"recent-activity/reactions/" {
			resp.Status, resp.Items = "unavailable", nil
		}
	}
	rows, err := r.memberActivity(context.Background(), r.st.Settings, member, "", false)
	if err != nil || len(r.frames) != 3 || r.frames[2].Object["url"] != member+"recent-activity/all/" || len(rows) != 2 || rows[1].Kind != "post" || rows[1].Profile != member {
		t.Fatal("wrong fallback or ambiguous X account used", rows, r.frames, err)
	}
	r.frames = nil
	r.st.Real.People = nil
	rows, err = r.memberActivity(context.Background(), r.st.Settings, xReaderPeer, "", false)
	if err != nil || len(r.frames) != 1 || len(rows) != 2 || rows[0].Profile != xReaderPeer {
		t.Fatal("missing public activity for a noncontact", rows, err)
	}
}

func TestMemberActivityInterruptedAndChanged(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		name   string
		change func(*approvalRig, *Reply)
	}{
		{"pause", func(_ *approvalRig, out *Reply) { out.Status = "paused" }},
		{"writer changed", func(r *approvalRig, _ *Reply) { r.st.Settings.AIKey = "new key" }},
		{"network changed", func(r *approvalRig, _ *Reply) { r.st.Settings.XAccount = xBase + "another" }},
		{"bridge session", func(r *approvalRig, _ *Reply) { r.bridgeSession++ }},
		{"muted", func(r *approvalRig, _ *Reply) { r.st.Real.People[0].Muted = true }},
		{"unlinked", func(r *approvalRig, _ *Reply) { r.st.Real.People[0].XProfile = "" }},
		{"disabled", func(r *approvalRig, _ *Reply) { r.st.Real.Research.Off = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := activityReaderRig(t)
			read := r.transform
			r.transform = func(cmd Object, resp *Reply) {
				read(cmd, resp)
				r.mu.Lock()
				tc.change(r, resp)
				r.mu.Unlock()
			}
			rows, err := r.memberActivity(context.Background(), r.st.Settings, xReaderPeer, "", false)
			if !errors.Is(err, ErrStale) || len(rows) != 0 || len(r.frames) != 1 {
				t.Fatal("changed target was used", rows, len(r.frames), err)
			}
			if tc.name == "pause" && !r.st.Paused {
				t.Fatal("pause ignored")
			}
		})
	}
}

func TestMemberActivitySkipsUnavailableReads(t *testing.T) {
	skipLegacyContract(t)
	r := activityReaderRig(t)
	cfg := r.st.Settings
	for _, profile := range []string{"", fixtureAccount, xReaderSelf, xBase + "home", li + "in/me/", "https://example.org/person"} {
		if rows, err := r.memberActivity(context.Background(), cfg, profile, "", false); err != nil || len(rows) != 0 {
			t.Fatal(profile, rows, err)
		}
	}
	r.st.Real.People[0].Muted = true
	if rows, err := r.memberActivity(context.Background(), cfg, member, "", true); err != nil || len(rows) > 0 {
		t.Fatal("muted activity returned", rows, err)
	}
	r.st.Real.People[0].Muted = false
	r.busy["send"] = true
	if rows, err := r.memberActivity(context.Background(), cfg, member, "", false); err != nil || len(rows) > 0 {
		t.Fatal("interfered with dispatch", rows, err)
	}
	delete(r.busy, "send")
	r.st.Paused = true
	if _, err := r.memberActivity(context.Background(), cfg, member, "", false); !errors.Is(err, ErrStale) {
		t.Fatal("paused workspace ignored")
	}
	if len(r.frames) != 0 {
		t.Fatal("unexpected browser activity", r.frames)
	}
}

func TestParseActivityEvidence(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	valid := Observation{ID: "prior", Profile: member, Author: "Jamie", Kind: "reply", URL: originalComment, Text: "Try a cold read. https://example.com/ @someone", Parent: "We can measure latency. private@example.org", Public: true, Date: "2026-12-01"}
	got, ok := parseActivity(valid, member, now)
	if !ok || got.Text != "Try a cold read." || got.Parent != "We can measure latency." {
		t.Fatal(got)
	}
	quoted := valid
	quoted.Text = "Can we measure the queue time?\n> Someone else's claim"
	if v, ok := parseActivity(quoted, member, now); !ok || v.Text != "Can we measure the queue time?" {
		t.Fatal("quoted material attributed to reply author", v)
	}
	for name, change := range map[string]func(*Observation){
		"retweet as original":   func(o *Observation) { o.Text = "RT @someone Another author's words." },
		"private":               func(o *Observation) { o.Public = false },
		"other author":          func(o *Observation) { o.Profile = fixtureAccount },
		"unsupported action":    func(o *Observation) { o.Kind = "message" },
		"no id":                 func(o *Observation) { o.ID = "" },
		"no actor":              func(o *Observation) { o.Author = "  " },
		"parent URL only":       func(o *Observation) { o.URL = fixturePost },
		"wrong post id":         func(o *Observation) { o.URL = strings.Replace(originalComment, "1234567890", "6666666", 1) },
		"expired":               func(o *Observation) { o.Date = now.AddDate(0, -7, 0).Format(time.RFC3339) },
		"future":                func(o *Observation) { o.Date = now.Add(time.Hour).Format(time.RFC3339) },
		"invalid date":          func(o *Observation) { o.Date = "unknown" },
		"oversize":              func(o *Observation) { o.Text = strings.Repeat("x", 24001) },
		"empty after redaction": func(o *Observation) { o.Text = "https://example.org/a" },
	} {
		o := valid
		change(&o)
		if _, ok := parseActivity(o, member, now); ok {
			t.Error("accepted", name)
		}
	}
	for _, tc := range []struct {
		kind, url string
		ok        bool
	}{
		{"reply", xReaderPost, true}, {"post", xReaderPost, true}, {"reply", activityOtherX, false},
		{"repost", activityOtherX, true}, {"repost", xReaderPost, false}, {"reaction", xReaderPost, false},
	} {
		o := valid
		o.Profile, o.Kind, o.URL = xReaderPeer, tc.kind, tc.url
		row, ok := parseActivity(o, xReaderPeer, now)
		if ok != tc.ok || ok && (row.Parent != "") != (tc.kind == "reply") {
			t.Errorf("%+v gave %+v", tc, row)
		}
	}
}

func TestActivityHistoryVisibilityScopeAndIdentity(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	cfg := Config{Account: fixtureAccount, Installation: fixtureInstall, XAccount: xReaderSelf, XInstallation: fixtureInstall}
	original := Observation{ID: "root", Kind: "post", Profile: li + "in/another-author/", URL: fixturePost, Text: "We are seeing storage stalls.", Public: true}
	reply := Observation{ID: "reply", Profile: member, Author: "Jamie", Kind: "comment", URL: originalComment, Text: "Did you check disk queues?"}
	x := readerPeerItem("notification", now)
	other := readerPeerItem("post", now)
	other.URL = xReaderPeer + "/status/987654"
	other.Text = "What changed in the scheduler?"
	b := Board{Items: []Observation{original, reply, x}}
	profiles := []string{member, xReaderPeer}
	rows, cache := b.activityHistory(cfg, profiles, "", now)
	if len(rows) != 2 || rows[0].Kind != "reply" || rows[1].Kind != "post" || len(cache) != 0 {
		t.Fatal("missed third-party reply or overstated notification", rows, cache)
	}
	cachedX, _ := parseActivity(other, xReaderPeer, now)
	cachedX.Checked = now.UnixMilli()
	cachedReply := rows[0]
	cachedReply.Checked = now.UnixMilli()
	it := researchItem{Key: "linked", Status: "ready"}
	it.attachActivity([]activityRow{cachedReply, cachedX}, cfg)
	b.Research.Items = []researchItem{it}
	rows, cache = b.activityHistory(cfg, profiles, strings.Replace(originalComment, "%3A", ":", 1), now)
	if len(rows) != 2 || !cache[xReaderPeer] || slices.ContainsFunc(rows, func(r activityRow) bool { return r.Kind == "reply" }) {
		t.Fatal("current comment not excluded or cache lost", rows)
	}
	changed := cfg
	changed.XInstallation = "new browser"
	rows, cache = b.activityHistory(changed, profiles, "", now)
	if len(cache) != 0 || len(rows) != 2 {
		t.Fatal("reused another session", rows, cache)
	}
	original.Public, other.Public = false, false
	b.Items = append(b.Items, original, other)
	rows, cache = b.activityHistory(cfg, profiles, "", now)
	if len(rows) != 1 || rows[0].URL != xReaderPost || len(cache) > 0 {
		t.Fatal("cache restored hidden evidence", rows, cache)
	}
}

func TestMemberActivityUnavailableBridgeEvidence(t *testing.T) {
	r := activityReaderRig(t)
	r.st.Real.People = nil
	cfg := r.st.Settings
	read := r.transform
	for _, mode := range []string{"wrong owner", "oversized", "unavailable"} {
		r.frames = nil
		r.transform = func(cmd Object, out *Reply) {
			read(cmd, out)
			switch mode {
			case "wrong owner":
				out.Account = xBase + "other"
			case "oversized":
				for len(out.Items) <= 20 {
					out.Items = append(out.Items, out.Items[0])
				}
			case "unavailable":
				out.Status = "unavailable"
			}
		}
		if rows, _ := r.memberActivity(context.Background(), cfg, xReaderPeer, "", false); len(rows) != 0 || len(r.frames) != 1 {
			t.Fatalf("%s produced evidence or retried: %+v", mode, rows)
		}
	}
	r.frames = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if rows, err := r.memberActivity(ctx, cfg, xReaderPeer, "", false); len(rows) != 0 || !errors.Is(err, context.Canceled) || len(r.frames) != 0 {
		t.Fatal("cancelled activity read", rows, err)
	}
	r.Hello.Version = ""
	x := readerPeerItem("post", r.clock)
	r.st.Real.Items = []Observation{x}
	if rows, err := r.memberActivity(context.Background(), cfg, xReaderPeer, "", false); len(rows) != 1 || rows[0].URL != x.URL || err != nil || len(r.frames) != 0 {
		t.Fatal("existing public activity unavailable without the new browser reader", rows, err)
	}
}
