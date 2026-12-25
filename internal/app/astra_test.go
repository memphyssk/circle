package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/siwc"
)

func TestAstraCredentialBoundaries(t *testing.T) {
	r, p := newApprovalRig(t, true)
	cfg := &r.st.Settings
	cfg.AIKey = "PRIVATE-project"
	cfg.CloudImages = true
	if !cfg.hasWriter() {
		t.Fatal("lost existing API choice")
	}
	cfg.OpenAI = siwc.Config{Mode: "plan", HostID: "PRIVATE-host", Active: "account-one"}
	first := siwc.Session{ID: "account-one", ClientID: "PRIVATE-registration", Email: "personal@example.org", Subject: "PRIVATE-subject", Access: "PRIVATE-access", Identity: "PRIVATE-identity", Refresh: "PRIVATE-renewal", Scope: "chatgpt.tokens.use.direct", Expiry: time.Now().Add(time.Hour).Unix(), Available: true}
	cfg.OpenAI.Save(first)
	other := first
	other.ID, other.ClientID, other.Access = "account-two", "PRIVATE-other", "PRIVATE-second"
	cfg.OpenAI.Save(other)
	state, err := r.Handle("state", p)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(state.(json.RawMessage))
	if strings.Contains(raw, "PRIVATE-") || !strings.Contains(raw, "Account 1") || !strings.Contains(raw, "Account 2") || !strings.Contains(raw, "gpt-6.2-sol") {
		t.Fatal("account view wrong or leaked a credential")
	}
	selected := r.writer(*cfg)
	if selected.Key != cfg.AIKey || selected.PlanToken == nil || selected.TextModel != editor.DefaultPlanTextModel {
		t.Fatal("image key or plan missing")
	}
	ctx := context.Background()
	access, err := selected.PlanToken(ctx)
	if err != nil || access != first.Access {
		t.Fatal("wrong identity")
	}
	selected.PlanBlocked("usage unavailable")
	if _, err = selected.PlanToken(ctx); err == nil || !cfg.hasWriter() {
		t.Fatal("blocked plan did not fail closed")
	}
	if _, err = r.Handle("astraRemoveKey", p); err != nil || cfg.AIKey != "" || cfg.CloudImages || !cfg.hasWriter() {
		t.Fatal("API removal affected ChatGPT")
	}
	r.busy["daily"] = true
	if _, err = r.Handle("astraLocal", p); err == nil {
		t.Fatal("switched during a job")
	}
	delete(r.busy, "daily")
	if _, err = r.Handle("astraLocal", p); err != nil || cfg.hasWriter() {
		t.Fatal("local text")
	}
	if _, err = selected.PlanToken(ctx); err == nil {
		t.Fatal("stale plan authorization")
	}
}

func TestAstraLogoutPreservesRegistration(t *testing.T) {
	r, p := newApprovalRig(t, true)
	cfg := &r.st.Settings
	cfg.AIKey = "saved"
	cfg.OpenAI = siwc.Config{Mode: "plan", Active: "alpha"}
	session := siwc.Session{ID: "alpha", ClientID: "registered", Subject: "subject", Identity: "login", Access: "token"}
	cfg.OpenAI.Save(session)
	// No refresh token, so no remote endpoint is contacted.
	r.astraJob("astraLogout", "", session, "", nil)
	prior, ok := cfg.OpenAI.Find(session.ID)
	if !ok || prior != session.SignedOut() || cfg.hasWriter() || cfg.OpenAI.Mode != "local" || cfg.AIKey != "saved" {
		t.Fatal("logout switched billing or retained credentials")
	}
	if _, err := r.Handle("astraKey", p); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := r.Handle("astraSelect", p); err == nil {
		t.Fatal("unknown ID accepted")
	}
	demo, d := newApprovalRig(t, false)
	if _, err := demo.Handle("astraLocal", d); err == nil {
		t.Fatal("demo changed account")
	}
}
