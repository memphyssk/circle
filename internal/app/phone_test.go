package app

import (
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/companion"
)

type phoneFixture struct{ closed bool }

func (f *phoneFixture) State() companion.Status {
	return companion.Status{Active: !f.closed, Connected: !f.closed}
}
func (f *phoneFixture) Connected() bool      { return !f.closed }
func (f *phoneFixture) Confirm(string) error { return nil }
func (f *phoneFixture) Close()               { f.closed = true }

func TestPhoneAndTelegramReferralPreview(t *testing.T) {
	r := &Referral{Name: "Maya Reed", Profile: "https://www.linkedin.com/in/maya-reed/", Why: "Maya measures SIMD latency.", Source: "https://www.linkedin.com/feed/update/urn:li:activity:125/", Excerpt: "Our SIMD benchmarks are in."}
	c := Card{Kind: "reply", Body: "Ask @Maya Reed about those numbers.", Referral: r}
	phone := phoneCard(c, time.UTC)
	info, ok := phone["Referral"].(Object)
	if !ok || len(info) != 4 || info["Name"] != r.Name || info["Why"] != r.Why || info["Profile"] != r.Profile || info["Source"] != r.Source || phone["Body"] != c.Body {
		t.Fatal("phone preview lost the reply or recommendation")
	}
	tg := tgPreview(c, 1, 1, time.UTC)
	for _, v := range []string{c.Body, "Recommending · @" + r.Name, r.Why, r.Profile, r.Source} {
		if !strings.Contains(tg, v) {
			t.Fatalf("telegram preview is missing %q", v)
		}
	}
	c.Referral = nil
	if phoneCard(c, time.UTC)["Referral"] != nil || strings.Contains(tgPreview(c, 1, 1, time.UTC), r.Why) {
		t.Fatal("removed recommendation still visible")
	}
}

func TestPhoneRevisionRequiresApproval(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPhoneRevisionRequiresApproval")
}

func TestPhoneRevocation(t *testing.T) {
	r, p := newApprovalRig(t, true, approvalPost())
	s := &phoneSession{server: &phoneFixture{}}
	r.Phone = s
	req := companion.Request{Action: "approve", Day: "old", ID: p.ID, Rev: p.Rev}
	if _, err := r.onPhone(s, req); err == nil {
		t.Fatal("accepted stale day")
	}
	req.Day, req.Action = day(r.clock), "options"
	if _, err := r.onPhone(s, req); err == nil {
		t.Fatal("accepted settings action")
	}
	p.phone = s
	r.do(t, "phoneStop", Params{Live: true})
	r.reject(t, "approve", p)
	req.Action = "queue"
	if _, err := r.onPhone(s, req); err == nil || s.valid() {
		t.Fatal("session still active")
	}
	r.check(t, "review", 0)
}

func TestPhoneThreadSchedulingInstruction(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPhoneThreadSchedulingInstruction")
}
func TestPhonePlatformInstructionAndBusyGuard(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPhonePlatformInstructionAndBusyGuard")
}
