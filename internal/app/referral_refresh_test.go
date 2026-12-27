package app

import (
	"context"
	"testing"
	"time"
)

func readReferralPost(t *testing.T, r *approvalRig, post Observation) Observation {
	t.Helper()
	r.transform = func(cmd Object, resp *Reply) {
		if cmd["source"] != "feed" || cmd["account"] != fixtureAccount {
			t.Fatalf("unexpected read: %v", cmd)
		}
		resp.Status, resp.Items = "ok", []Observation{post}
	}
	if err := r.read(context.Background(), "feed", ""); err != nil {
		t.Fatal(err)
	}
	for _, o := range r.st.Real.Items {
		if o.ID == post.ID {
			return o
		}
	}
	t.Fatal("missing LinkedIn feed evidence")
	return Observation{}
}

func TestReferralLinkedInFeedDegree(t *testing.T) {
	skipLegacyContract(t)
	r := stagedReplyRig(t)
	post := Observation{ID: "example", Kind: "post", Author: "Ada Lee", Profile: refLI, URL: refPost,
		Text: refText, Public: true, Date: r.clock.Add(-time.Hour).Format(time.RFC3339)}
	b := &r.st.Real
	readReferralPost(t, r, post)
	targets := b.replyTargets(r.st.Settings, r.clock, true, false)
	if len(targets) != 1 || len(b.referralMatches(targets[0], r.clock, nil)) != 0 {
		t.Fatal("a public post alone should not establish a connection")
	}
	post.Details = &feedExtra{Connected: true, Caption: "page metadata"}
	got := readReferralPost(t, r, post)
	matches := b.referralMatches(targets[0], r.clock, nil)
	if got.Degree != 1 || got.Details != nil || len(matches) != 1 || matches[0].Profile != refLI {
		t.Fatalf("first-degree relationship was not retained: %+v, matches %v", got, matches)
	}
	post.Details = nil
	if got = readReferralPost(t, r, post); got.Degree != 1 || len(b.referralMatches(targets[0], r.clock, nil)) != 1 {
		t.Fatal("a rescan without metadata lost the first-degree relationship")
	}
}

func TestReferralRelativeDateRescan(t *testing.T) {
	skipLegacyContract(t)
	r := stagedReplyRig(t)
	post := Observation{ID: "example", Kind: "post", Author: "Ada Lee", Profile: refLI, URL: refPost, Details: &feedExtra{Connected: true},
		Text: refText, Public: true, Date: r.clock.Add(-time.Hour).Format(time.RFC3339)}
	readReferralPost(t, r, post)
	if err := r.personalizeNetworks(context.Background(), r.clock, r.st.Settings, testRecommender(), true, false); err != nil {
		t.Fatal(err)
	}
	b := &r.st.Real
	if len(b.Cards) != 1 || b.Cards[0].Referral == nil {
		t.Fatal("expected one LinkedIn recommendation")
	}
	c := b.Cards[0]
	// Both rescans inspect a pending approval. Schedule it after the
	// simulated rescan so the asynchronous tick cannot start delivery.
	r.do(t, "edit", Params{Live: true, ID: c.ID, Rev: c.Rev, Body: c.Body, At: r.clock.Add(20 * time.Minute).UnixMilli()})
	c = b.Cards[0]
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.mu.Lock()
	approved := b.Cards[0]
	// Chrome reconstructs the timestamp from a label such as "1h ago".
	r.clock = r.clock.Add(3 * time.Minute)
	r.mu.Unlock()
	post.Date = r.clock.Add(-time.Hour).Format(time.RFC3339)
	got := readReferralPost(t, r, post)
	next := b.Cards[0]
	if got.Date != post.Date || next.Referral == nil || next.Referral.Proof != approved.Referral.Proof ||
		next.Status != "approved" || next.Rev != approved.Rev || next.ApprovedHash != approved.ApprovedHash || b.guardPackage(next, r.clock) != nil {
		t.Fatal("timestamp drift invalidated unchanged public evidence", next)
	}
	post.Text += " Correction: no writes were lost."
	readReferralPost(t, r, post)
	next = b.Cards[0]
	if next.Referral != nil || next.ApprovedHash != "" || next.Status != "review" || next.Body != refPlain {
		t.Fatal("an actual change to the evidence retained the authorization")
	}
}

func TestRemoveReferralKeepsSchedule(t *testing.T) {
	skipLegacyContract(t)
	r := stagedReplyRig(t)
	addReferralExample(&r.st.Real, r.clock, true)
	if err := r.personalizeNetworks(context.Background(), r.clock, r.st.Settings, testRecommender(), false, true); err != nil {
		t.Fatal(err)
	}
	if len(r.st.Real.Cards) != 1 || r.st.Real.Cards[0].Referral == nil {
		t.Fatal("expected one X recommendation")
	}
	c := r.st.Real.Cards[0]
	at := r.clock.Add(2 * time.Hour).UnixMilli()
	r.do(t, "edit", Params{Live: true, ID: c.ID, Rev: c.Rev, Body: c.Body, At: at})
	c = r.st.Real.Cards[0]
	r.do(t, "removeReferral", Params{Live: true, ID: c.ID, Rev: c.Rev})
	next := r.st.Real.Cards[0]
	if next.At != at || next.Rev != c.Rev+1 || next.Referral != nil || next.Body != refPlain || next.Status != "review" || next.ApprovedHash != "" {
		t.Fatal("removing the recommendation should preserve the scheduled review", next)
	}
}
