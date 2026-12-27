package app

import (
	"encoding/json"
	"github.com/local/circle/internal/companion"
	"strings"
	"testing"
	"time"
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
	skipLegacyContract(t)
	post := approvalPost()
	post.Body += " What would you recommend?"
	r, p := newApprovalRig(t, true, post)
	s := &phoneSession{server: &phoneFixture{}}
	r.Phone = s
	req := companion.Request{Action: "queue", Day: day(r.clock), ID: p.ID, Rev: p.Rev}
	queue, err := r.onPhone(s, req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(queue)
	if !strings.Contains(string(data), post.Body) || strings.Contains(string(data), "iVBOR") {
		t.Fatal("queue projection")
	}
	req.Action = "image"
	image, err := r.onPhone(s, req)
	if err != nil || !strings.HasPrefix(image.(string), "data:image/png;base64,") {
		t.Fatal("missing preview", err)
	}
	req.Action = "edit"
	if _, err := r.onPhone(s, req); err == nil {
		t.Fatal("direct phone edits should no longer be possible")
	}
	req.Action, req.Feedback = "revise", "Remove the question."
	if _, err := r.onPhone(s, req); err != nil {
		t.Fatal(err)
	}
	edited := r.settled(t, 0).Cards[0]
	if edited.Rev != 2 || edited.Status != "review" || edited.Body != approvalPost().Body || edited.Body == req.Feedback || edited.Alt != post.Alt || edited.Comment != post.Comment {
		t.Fatal("revision or package not preserved")
	}
	req.Feedback = ""
	req.Action = "approve"
	if _, err := r.onPhone(s, req); err == nil {
		t.Fatal("stale approval")
	}
	req.Rev = edited.Rev
	if _, err := r.onPhone(s, req); err != nil {
		t.Fatal(err)
	}
	r.check(t, "confirmed", 3)
	if _, err := r.onPhone(s, req); err == nil {
		t.Fatal("repeated approval")
	}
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
	skipLegacyContract(t)
	post := approvalPost()
	post.Network, post.Account, post.Comment = "x", xReaderSelf, post.URL
	post.Thread = []string{"One more thing to check."}
	r, p := newApprovalRig(t, true, post)
	r.st.Settings.XAccount = xReaderSelf
	s := &phoneSession{server: &phoneFixture{}}
	r.Phone = s
	req := companion.Request{Action: "revise", Day: day(r.clock), ID: p.ID, Rev: p.Rev, Feedback: "Schedule it at 5 pm"}
	if _, err := r.onPhone(s, req); err != nil {
		t.Fatal(err)
	}
	c := r.settled(t, 0).Cards[0]
	if len(c.Thread) != 1 || c.Thread[0] != post.Thread[0] || c.Comment != post.Comment || c.Rev != 2 || c.Status != "review" || c.At != r.clock.Add(5*time.Hour).UnixMilli() {
		t.Fatal("adjustment failed to preserve the X thread and schedule")
	}
}
func TestPhonePlatformInstructionAndBusyGuard(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true, approvalPost())
	r.st.Settings.XAccount = xReaderSelf
	s := &phoneSession{server: &phoneFixture{}}
	r.Phone = s
	req := companion.Request{Action: "revise", Day: day(r.clock), ID: p.ID, Rev: p.Rev}
	for _, bad := range []string{"   ", strings.Repeat("a", 1501), "adjust\x00"} {
		req.Feedback = bad
		if _, err := r.onPhone(s, req); err == nil {
			t.Fatal("empty, oversized or malformed instructions accepted")
		}
	}
	r.revising = p.ID
	if v, err := r.onPhone(s, companion.Request{Action: "queue"}); err != nil || v.(Object)["Revising"] != true || v.(Object)["Cards"].([]Object)[0]["Revising"] != true {
		t.Fatal("missing progress", v, err)
	}
	for _, action := range []string{"approve", "deny", "revise"} {
		req.Action = action
		req.Feedback = ""
		if _, err := r.onPhone(s, req); err == nil {
			t.Fatalf("revision in progress allowed %s", action)
		}
	}
	r.revising = ""
	req.Action, req.Feedback = "revise", "Adapt this post for X."
	if _, err := r.onPhone(s, req); err != nil {
		t.Fatal(err)
	}
	c := r.settled(t, 0).Cards[0]
	if c.Status != "review" || c.Rev != 2 || c.Network != "x" || c.Account != xReaderSelf || c.Body == req.Feedback {
		t.Fatal("phone did not return platform revision to review", c)
	}
}
