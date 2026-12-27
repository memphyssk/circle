package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

type growthModel func(editor.NetworkFitRequest) ([]editor.NetworkMatch, error)

func (f growthModel) NetworkFit(_ context.Context, req editor.NetworkFitRequest) ([]editor.NetworkMatch, error) {
	return f(req)
}

func growthTestMatches(req editor.NetworkFitRequest) ([]editor.NetworkMatch, error) {
	var out []editor.NetworkMatch
	for i, p := range req.Candidates {
		m := editor.NetworkMatch{Index: i, Reason: "Their work on sparse decoding matches your inference research.", Topic: "Sparse decoding"}
		if p.Site == "linkedin" {
			m.Note = "Your results on sparse decoding caught my eye. What changed at larger batch sizes?"
		}
		out = append(out, m)
	}
	return out, nil
}
func growthRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.Hello.Version = bridge.TabVersion
	r.st.Settings.AIKey = "fixture-key"
	b := &r.st.Real
	b.Items = []Observation{
		{ID: "owner", Kind: "own", Author: "Owner", Profile: fixtureAccount, Public: true, URL: li + "feed/update/urn:li:activity:11111111/", Date: r.clock.Add(-2 * time.Hour).Format(time.RFC3339), Text: "We are building a sparse decoding runtime for edge inference."},
		{ID: "other", Kind: "post", Author: "Alex Sand", Profile: li + "in/alexsand/", URL: fixturePost, Public: true, Date: r.clock.Add(-time.Hour).Format(time.RFC3339), Text: "We shipped a sparse decoding benchmark for edge inference, cutting latency by half."},
		{ID: "otherX", Kind: "post", Author: "Ada West", Profile: xReaderPeer, URL: xReaderPost, Public: true, Date: r.clock.Add(-time.Minute).Format(time.RFC3339), Text: "I published our kernel for sparse decoding, with benchmarks for edge inference."},
	}
	r.transform = func(cmd Object, resp *Reply) {
		resp.Account = cmd["account"].(string)
		url := cmd["url"].(string)
		resp.URL = url
		if cmd["type"] == "read" {
			if cmd["source"] != "profile" || cmd["limit"] != 1 {
				t.Errorf("unexpected visit %v", cmd)
			}
			name := "Alex Sand"
			if url == xReaderPeer {
				name = "Ada West"
			}
			resp.Status = "ok"
			resp.Items = []Observation{{ID: "profile:" + url, URL: url, Profile: url, Kind: "profile", Author: name, Text: "Inference runtime research lead"}}
		}
	}
	return r
}
func growthRun(t *testing.T, r *approvalRig, m growthModel) {
	t.Helper()
	if err := r.runGrowth(context.Background(), m); err != nil {
		t.Fatal(err)
	}
}
func TestNetworkGrowthAutomaticDispatch(t *testing.T) {
	skipLegacyContract(t)
	r := growthRig(t)
	b := &r.st.Real
	v := b.growthView(r.clock)
	if v.LinkedIn != "auto" || v.X != "auto" || v.LinkedInLimit != 20 || v.XLimit != 5 || v.Note || !r.growthDue(r.clock) {
		t.Fatalf("defaults: %+v", v)
	}
	raw, _ := json.Marshal(r.scoutView())
	if !strings.Contains(string(raw), `"LinkedIn":"auto"`) {
		t.Fatal("missing UI projection")
	}
	growthRun(t, r, func(req editor.NetworkFitRequest) ([]editor.NetworkMatch, error) {
		if len(req.Candidates) != 2 || !strings.Contains(req.Owner, "edge inference") || strings.Contains(req.Owner, "latency by half") {
			t.Fatalf("inputs %+v", req)
		}
		for _, c := range req.Candidates {
			if c.Title != "Inference runtime research lead" || len(c.Posts) != 1 {
				t.Fatal("missing role or subject post")
			}
		}
		return growthTestMatches(req)
	})
	if r.growthDue(r.clock) || len(b.Cards) != 2 || len(r.frames) != 2 {
		t.Fatalf("stored %d cards, %d reads, %s", len(b.Cards), len(r.frames), b.Scout.GrowthStatus)
	}
	for _, c := range b.Cards {
		if c.Status != "approved" || c.hash() != c.ApprovedHash || !c.Scout.Automatic || !c.Scout.Growth || c.Scout.URL == c.URL || c.Kind != "connect" && c.Kind != "follow" {
			t.Fatalf("bad card %+v", c)
		}
		if err := r.allowed(c); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		r.Tick()
		saved := r.settled(t, 3+i)
		f := r.frames[2+i]
		c := saved.Cards[i]
		if f.Object["kind"] != c.Kind || f.Object["url"] != c.Profile || f.Object["agentic"] != true || f.Object["judgment"] != true || f.Object["body"] != c.Body || f.Object["targetText"] != "" {
			t.Fatalf("wrong execution: %+v", f.Object)
		}
		if c.Status != "confirmed" {
			t.Fatalf("%s: %s %s", c.Kind, c.Status, c.Result)
		}
	}
	if !b.xPerson("Ada West", xReaderPeer).Following || b.Scout.Tracks[scoutID(fixtureAccount, b.Items[1].Profile)].Stage != "invited" {
		t.Fatal("missing relationship update")
	}
	r.clock = r.clock.Add(24 * time.Hour)
	r.prune()
	growthRun(t, r, growthTestMatches)
	if len(b.Cards) != 0 || len(r.frames) != 4 {
		t.Fatal("retried a completed relationship")
	}
}
func TestNetworkGrowthPreferences(t *testing.T) {
	r := growthRig(t)
	b := &r.st.Real
	p := Params{Live: true, Scout: scoutParams{LinkedIn: "review", X: "off", LinkedInLimit: 1, XLimit: 1, Note: true}}
	r.do(t, "scoutGrowth", p)
	growthRun(t, r, growthTestMatches)
	if len(r.frames) != 1 || len(b.Cards) != 1 {
		t.Fatal("disabled platform was used or no note")
	}
	c := b.Cards[0]
	if c.Kind != "invitation" || c.Status != "review" || c.Scout.Automatic || !strings.Contains(c.Body, "batch sizes") || r.growthAvailable(r.clock) {
		t.Fatalf("note: %+v", c)
	}
	p.Scout.LinkedIn = "auto"
	r.do(t, "scoutGrowth", p)
	if b.Cards[0].Status != "review" {
		t.Fatal("retroactive approval")
	}
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	if b.Cards[0].Status != "approved" {
		t.Fatal("manual approval failed")
	}
	p.Scout.LinkedInLimit = 21
	r.reject(t, "scoutGrowth", p)
	p.Scout.LinkedInLimit = 2
	p.Scout.X = "bad"
	r.reject(t, "scoutGrowth", p)
}
func TestNetworkGrowthChangeBeforeSend(t *testing.T) {
	r := growthRig(t)
	growthRun(t, r, growthTestMatches)
	r.do(t, "scoutGrowth", Params{Live: true, Scout: scoutParams{LinkedIn: "off", X: "auto", LinkedInLimit: 3, XLimit: 5}})
	for _, c := range r.st.Real.Cards {
		if c.Kind == "connect" && (c.Status != "review" || c.ApprovedHash != "" || c.Scout.Automatic) {
			t.Fatal("pending automatic action survived disable")
		}
		if c.Kind == "follow" && c.Status != "approved" {
			t.Fatal("unrelated approval revoked")
		}
	}
}
func TestNetworkGrowthSkipsIneligible(t *testing.T) {
	skipLegacyContract(t)
	for _, test := range []string{"no owner", "private", "known", "hold", "muted", "expired", "seen", "already invited", "paused", "unpaired", "wrong profile", "ranking empty", "writer unavailable", "changed session", "changed post", "writer error", "daily cap", "storage"} {
		t.Run(test, func(t *testing.T) {
			r := growthRig(t)
			b := &r.st.Real
			b.Scout.Growth = growthSettings{"auto", "off", 20, 5, false}
			post := &b.Items[1]
			m := growthModel(growthTestMatches)
			read := false
			switch test {
			case "no owner":
				b.Items[0].Public = false
			case "private":
				post.Public = false
			case "known":
				post.Degree = 1
			case "hold":
				b.Scout.Tracks = map[string]scoutTrack{scoutID(fixtureAccount, post.Profile): {Held: r.clock.Add(time.Hour).UnixMilli()}}
			case "muted":
				b.person(post.Author, "", post.Profile).Muted = true
			case "expired":
				post.Date = r.clock.Add(-15 * 24 * time.Hour).Format(time.RFC3339)
			case "seen":
				read = true
				growthRun(t, r, func(editor.NetworkFitRequest) ([]editor.NetworkMatch, error) { return nil, nil })
			case "already invited":
				b.Last["invited:"+digest([]byte(mentionKey(post.Profile)))] = 1
			case "paused":
				r.st.Paused = true
			case "unpaired":
				r.Hello.Account = ""
			case "wrong profile":
				read = true
				r.transform = func(cmd Object, resp *Reply) {
					resp.Account = fixtureAccount
					resp.Status = "ok"
					resp.Items = []Observation{{ID: "wrong", Kind: "profile", Author: post.Author, Profile: fixtureAccount, URL: fixtureAccount, Text: "Senior scientist"}}
				}
			case "ranking empty":
				read = true
				m = func(editor.NetworkFitRequest) ([]editor.NetworkMatch, error) { return nil, nil }
			case "writer unavailable":
				r.st.Settings.AIKey = ""
			case "changed session":
				read = true
				m = func(x editor.NetworkFitRequest) ([]editor.NetworkMatch, error) {
					r.bridgeSession++
					return growthTestMatches(x)
				}
			case "changed post":
				read = true
				m = func(x editor.NetworkFitRequest) ([]editor.NetworkMatch, error) {
					post.Public = false
					return growthTestMatches(x)
				}
			case "writer error":
				read = true
				m = func(editor.NetworkFitRequest) ([]editor.NetworkMatch, error) { return nil, errors.New("mock error") }
			case "daily cap":
				for i := 0; i < 20; i++ {
					if err := b.add(Card{Kind: "invitation", Title: fmt.Sprint(i)}, r.clock); err != nil {
						t.Fatal(err)
					}
				}
			case "storage":
				read = true
				r.store.fail = "approved"
			}
			before := len(b.Cards)
			err := r.runGrowth(context.Background(), m)
			if (test == "storage" || test == "changed session") && err == nil {
				t.Fatal("expected failure")
			}
			if len(r.st.Real.Cards) != before || read && len(r.frames) != 1 || !read && len(r.frames) != 0 {
				t.Fatalf("cards %d, frames %d, err %v", len(r.st.Real.Cards), len(r.frames), err)
			}
		})
	}
}

func TestNetworkGrowthLimitsAndCancel(t *testing.T) {
	r := growthRig(t)
	r.do(t, "scoutGrowth", Params{Live: true, Scout: scoutParams{LinkedIn: "auto", X: "auto", LinkedInLimit: 3, XLimit: 5}})
	b := &r.st.Real
	for i := 0; i < 8; i++ {
		o := b.Items[1]
		o.ID = fmt.Sprintf("post%d", i)
		o.URL = fmt.Sprintf("%sfeed/update/urn:li:activity:78900%d/", li, i)
		o.Profile = fmt.Sprintf("%sin/researcher-%d/", li, i)
		o.Author = fmt.Sprintf("Alex West%s", string(rune('a'+i)))
		b.Items = append(b.Items, o, Observation{ID: "profile" + o.ID, Profile: o.Profile, URL: o.Profile, Seen: r.clock.UnixMilli(), Kind: "profile", Author: o.Author, Text: "Research lead"})
	}
	growthRun(t, r, growthTestMatches)
	v := b.growthView(r.clock)
	if len(b.Cards) != 4 || v.XToday != 1 || v.LinkedInToday != 3 {
		t.Fatalf("limits %+v", v)
	}
	c := b.Cards[0]
	r.do(t, "cancel", Params{ID: c.ID, Rev: c.Rev, Live: true})
	if b.Cards[0].Scout.Automatic || b.Cards[0].ApprovedHash != "" || b.Cards[0].Status != "review" {
		t.Fatal("cancel did not clear automatic authority")
	}
	growthRun(t, r, growthTestMatches)
	if b.Cards[0].Status != "review" || len(b.Cards) != 4 {
		t.Fatal("selection exceeded limits or auto-approved a canceled action")
	}
}

func TestNetworkGrowthRespectsFeedRelationship(t *testing.T) {
	skipLegacyContract(t)
	r := growthRig(t)
	b := &r.st.Real
	seen := b.Items[1]
	r.feed.posts = map[string]*feedPost{"connected": {Observation: seen, Owner: fixtureAccount, Site: "linkedin", Extra: &feedExtra{Connected: true}}}
	b.xPerson(b.Items[2].Author, xReaderPeer).Follower = true
	growthRun(t, r, growthTestMatches)
	if len(b.Cards) != 1 || b.Cards[0].Kind != "follow" {
		t.Fatal("existing LinkedIn connection or incoming follower conflated with following")
	}
}

func TestNetworkGrowthAutomaticSchedule(t *testing.T) {
	r := growthRig(t)
	r.st.Real.Items[1].Public = false
	r.st.Real.Items[2].Public = false
	r.st.Settings.Auto = false
	r.st.Real.LinkedInRun = ProfileRun{Account: fixtureAccount, Installation: fixtureInstall, AttemptVersion: bridge.TabVersion, Attempt: r.clock.UnixMilli(), Scanned: r.clock.UnixMilli(), Built: r.clock.UnixMilli()}
	r.st.Real.XRun = ProfileRun{Account: xReaderSelf, Installation: fixtureInstall, AttemptVersion: bridge.TabVersion, Attempt: r.clock.UnixMilli(), Scanned: r.clock.UnixMilli(), Built: r.clock.UnixMilli()}
	r.Tick()
	b := r.settled(t, 0)
	if b.Scout.GrowthLastRun != r.clock.UnixMilli() || r.growthDue(r.clock.Add(time.Hour)) || !r.growthDue(r.clock.Add(2*time.Hour)) {
		t.Fatalf("idle check cadence %+v", b.Scout)
	}
}
