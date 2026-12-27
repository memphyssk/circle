package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNoSecretView(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	r.st.Settings.AIKey = "never-export-secret"
	r.st.Settings.Gmail.RefreshToken = "never-export-refresh"
	r.st.Settings.Gmail.ClientSecret = "never-export-client"
	v, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	b, e := json.Marshal(v)
	if e != nil || strings.Contains(string(b), "never-export") {
		t.Fatal("secret in public view")
	}
}
func TestPairWithLiveDefaultsReleasesOnlyApprovedVersion(t *testing.T) {
	skipLegacyContract(t)
	post := approvalPost()
	post.Account = ""
	r, p := newApprovalRig(t, true)
	r.do(t, "unlink", p)
	r.mu.Lock()
	err := r.mutate(func(_ *State, b *Board) error {
		// This fixture tests delivery without launching a real morning news refresh.
		b.Last["daily"] = r.clock.UnixMilli()
		return b.add(post, r.clock)
	})
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	old := r.check(t, "review", 0)
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount, Write: true, Auto: true})
	c := r.check(t, "review", 0)
	if !r.st.Settings.Write || !r.st.Settings.Auto || c.Account != fixtureAccount || c.Rev <= old.Rev {
		t.Fatal("pairing did not bind the new review to a live profile")
	}
	p.ID, p.Rev = old.ID, old.Rev
	r.reject(t, "approve", p)
	r.check(t, "review", 0)
	p.Rev = c.Rev
	r.do(t, "approve", p)
	r.check(t, "confirmed", 3)
}

func TestPairClearsScheduled(t *testing.T) {
	skipLegacyContract(t)
	post := approvalPost()
	r, p := newApprovalRig(t, true, post)
	p.Body, p.Alt, p.Comment = post.Body, post.Alt, post.Comment
	p.At = r.clock.Add(30 * time.Minute).UnixMilli()
	r.do(t, "edit", p)
	p.Rev++
	r.do(t, "approve", p)
	r.check(t, "approved", 0)
	r.reply(Reply{Type: "hello", Installation: "00000000-0000-4000-8000-000000000033", Account: fixtureAccount})
	r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
	r.check(t, "review", 0)
	r.reject(t, "approve", p)
}
