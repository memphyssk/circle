package app

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
)

const oldXAudienceError = "X audience or reply participants could not be verified."

// Use the same state projection as the Mac, including omission of the previous
// approval token. Recoverability is derived from the actual card on the engine.
func xRecoveryState(t *testing.T, r *approvalRig, eligible bool, status string) Card {
	t.Helper()
	raw, err := r.Handle("state", Params{})
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cards         []Card
		Total, XPosts int
		Review        struct{ Order []string }
		Attention     []struct {
			ID    string
			Count int
		}
	}
	if err := json.Unmarshal(raw.(json.RawMessage), &v); err != nil {
		t.Fatal(err)
	}
	if v.Total != 1 || v.XPosts != 1 || len(v.Cards) != 1 {
		t.Fatalf("got %d slots, %d X posts and %d cards", v.Total, v.XPosts, len(v.Cards))
	}
	c := v.Cards[0]
	if c.ApprovedHash != "" || c.CanRestoreX != eligible || c.Status != status {
		t.Fatalf("restore=%v, status=%s, want %v/%s", c.CanRestoreX, c.Status, eligible, status)
	}
	attention := 0
	for _, issue := range v.Attention {
		if issue.ID == "delivery" {
			attention += issue.Count
		}
	}
	needs := status == "failed" || status == "unknown" || status == "partial"
	if (needs && attention != 1) || (!needs && attention != 0) {
		t.Fatalf("delivery count %d for %s", attention, status)
	}
	if status == "review" && (len(v.Review.Order) != 1 || v.Review.Order[0] != c.ID) || status != "review" && len(v.Review.Order) != 0 {
		t.Fatalf("wrong pending list %v for %s", v.Review.Order, status)
	}
	return c
}

func xRecoveryRig(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r := newXReaderFixture(t)
	r.st.Settings.AIKey = "fixture-key"
	r.reply(profileHello(fixtureAccount, xReaderSelf))
	// Keep the fixture focused on publishing when the idle scheduler runs.
	for _, net := range []string{"linkedin", "x"} {
		run := r.st.Real.profileRun(net)
		run.Account = r.st.Settings.ownerID(net).profile
		run.Installation = fixtureInstall
		run.Attempt, run.Scanned = r.clock.UnixMilli(), r.clock.UnixMilli()
		run.AttemptVersion = bridge.TabVersion
	}
	post := xReviewPost()
	if err := r.st.Real.add(post, r.clock); err != nil {
		t.Fatal(err)
	}
	c := &r.st.Real.Cards[0]
	return r, Params{Live: true, ID: c.ID, Rev: c.Rev}
}

func TestRestoreXPostRequiresNewApproval(t *testing.T) {
	skipLegacyContract(t)
	for _, reason := range []string{oldXAudienceError, "X preflight: Could not verify the audience."} {
		t.Run(reason, func(t *testing.T) {
			r, p := xRecoveryRig(t)
			normal := r.transform
			r.transform = func(cmd Object, resp *Reply) {
				normal(cmd, resp)
				resp.Status, resp.URL, resp.Reason = "error", "", reason
			}
			r.do(t, "approve", p)
			failed := r.check(t, "failed", 2)
			if failed.Result != reason || failed.ApprovedHash == "" || failed.CanRestoreX {
				t.Fatal("failed attempt not saved cleanly")
			}
			// A later start must not need the old authorization to still be timely.
			r.mu.Lock()
			r.clock = r.clock.Add(15 * time.Minute)
			r.mu.Unlock()
			xRecoveryState(t, r, true, "failed")
			r.reject(t, "restoreXPost", Params{Live: true, ID: p.ID, Rev: p.Rev + 1})
			r.reject(t, "restoreXPost", Params{ID: p.ID, Rev: p.Rev})
			r.reject(t, "approve", p)
			r.reply(profileHello(fixtureAccount, ""))
			xRecoveryState(t, r, false, "failed")
			r.reject(t, "restoreXPost", p)
			r.reply(profileHello(fixtureAccount, xReaderSelf))
			xRecoveryState(t, r, true, "failed")
			r.do(t, "restoreXPost", p)
			restored := r.check(t, "review", 2)
			if restored.ID != failed.ID || restored.Day != failed.Day || restored.Slot != failed.Slot || restored.Rev != failed.Rev+1 ||
				restored.Body != failed.Body || restored.Comment != failed.Comment || !bytes.Equal(restored.Image, failed.Image) ||
				restored.At != 0 || restored.Expires != 0 || restored.Approved != 0 || restored.Result != "" || restored.ApprovedHash != "" {
				t.Fatal("restoration changed the post or retained authority")
			}
			xRecoveryState(t, r, false, "review")
			r.reject(t, "restoreXPost", p)
			r.reject(t, "approve", p)
			r.check(t, "review", 2)
			r.transform = normal
			p.Rev = restored.Rev
			r.do(t, "approve", p)
			r.check(t, "confirmed", 5) // original plus separate, verified source reply
			xRecoveryState(t, r, false, "confirmed")
			r.reject(t, "restoreXPost", p)
		})
	}
}

func TestRestoreXPostRefusesConflictingReceipt(t *testing.T) {
	skipLegacyContract(t)
	for _, field := range []string{"url", "receipt"} {
		t.Run(field, func(t *testing.T) {
			r, p := xRecoveryRig(t)
			r.transform = func(_ Object, resp *Reply) {
				resp.Account, resp.Status, resp.Reason = xReaderSelf, "error", oldXAudienceError
				resp.URL = xReaderPublished
				if field == "receipt" {
					resp.Receipt, resp.URL = resp.URL, ""
				}
			}
			r.do(t, "approve", p)
			r.check(t, "unknown", 2)
			xRecoveryState(t, r, false, "unknown")
			r.reject(t, "restoreXPost", p)
		})
	}
}

func TestRestoreXPostRejectsOtherOutcomes(t *testing.T) {
	skipLegacyContract(t)
	for name, change := range map[string]func(*approvalRig, *Card){
		"unknown":            func(_ *approvalRig, c *Card) { c.Status = "unknown" },
		"partial":            func(_ *approvalRig, c *Card) { c.Status = "partial" },
		"sent":               func(_ *approvalRig, c *Card) { c.Status = "confirmed" },
		"sent parent":        func(_ *approvalRig, c *Card) { c.Permalink = xReaderPublished },
		"thread receipt":     func(_ *approvalRig, c *Card) { c.ThreadReceipts = []string{xReaderPublished} },
		"unrelated failure":  func(_ *approvalRig, c *Card) { c.Result = "Chrome disconnected." },
		"suffix":             func(_ *approvalRig, c *Card) { c.Result += " Lost receipt." },
		"embedded preflight": func(_ *approvalRig, c *Card) { c.Result = "Source reply failed. X preflight: unavailable" },
		"reply":              func(_ *approvalRig, c *Card) { c.Kind = "comment"; c.ApprovedHash = c.hash() },
		"wrong network":      func(_ *approvalRig, c *Card) { c.Network = ""; c.ApprovedHash = c.hash() },
		"changed package":    func(_ *approvalRig, c *Card) { c.Body += " Changed." },
		"changed pairing":    func(r *approvalRig, _ *Card) { r.reply(profileHello(fixtureAccount, xReaderPeer)) },
		"new installation":   func(r *approvalRig, _ *Card) { r.st.Settings.XInstallation = "other" },
		"permission revoked": func(r *approvalRig, _ *Card) { r.st.Settings.XWrite = false },
		"paused":             func(r *approvalRig, _ *Card) { r.st.Paused = true },
		"busy editing":       func(r *approvalRig, c *Card) { r.revising = c.ID },
		"expired source":     func(_ *approvalRig, c *Card) { c.FormatID = "missing"; c.ApprovedHash = c.hash() },
		"no prior approval":  func(_ *approvalRig, c *Card) { c.ApprovedHash = "" },
	} {
		t.Run(name, func(t *testing.T) {
			r, p := xRecoveryRig(t)
			c := &r.st.Real.Cards[0]
			c.Status, c.Result, c.Approved = "failed", oldXAudienceError, r.clock.UnixMilli()
			c.ApprovedHash = c.hash()
			change(r, c)
			if r.view()["Cards"].([]Card)[0].CanRestoreX {
				t.Fatal("unsafe recovery advertised")
			}
			r.reject(t, "restoreXPost", p)
			if r.st.Real.Cards[0].Status != c.Status || len(r.frames) > 0 {
				t.Fatal("changed state or dispatched")
			}
		})
	}
}

func TestRestoreXPostRolloverAndDismissal(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"midnight", "demo", "dismiss", "save failure"} {
		t.Run(mode, func(t *testing.T) {
			r, p := xRecoveryRig(t)
			c := &r.st.Real.Cards[0]
			c.Status, c.Result, c.Approved, c.At = "failed", oldXAudienceError, r.clock.UnixMilli(), r.clock.UnixMilli()
			c.ApprovedHash = c.hash()
			switch mode {
			case "midnight":
				r.clock = r.clock.Add(24 * time.Hour)
				if r.canRestoreXPost(*c, r.clock) {
					t.Fatal("yesterday's failure offered")
				}
			case "demo":
				r.st.Live = false
				r.st.Demo = r.st.Real
				p.Live = false
				if r.canRestoreXPost(*c, r.clock) {
					t.Fatal("live recovery in demo")
				}
			case "dismiss":
				r.do(t, "reconcile", p)
				xRecoveryState(t, r, false, "closed")
			case "save failure":
				r.store.fail = "review"
				r.reject(t, "restoreXPost", p)
				xRecoveryState(t, r, true, "failed")
				r.store.fail = ""
				r.do(t, "restoreXPost", p)
				if r.check(t, "review", 0).At != 0 {
					t.Fatal("scheduled time retained")
				}
			}
			r.reject(t, "restoreXPost", p)
			if len(r.frames) > 0 {
				t.Fatal("recovery dispatched an action")
			}
		})
	}
}
