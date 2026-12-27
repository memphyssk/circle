package app

import (
	"github.com/local/circle/internal/companion"
	"testing"
)

// Simulate a local decision while a real approved image is being chunked.
// Send deliberately goes through the normal command and storage paths.
type withdrawingBrowser struct {
	r        *approvalRig
	decision Params
	changed  bool
	err      error
}

func (b *withdrawingBrowser) Send(v any) error {
	if err := b.r.Send(v); err != nil {
		return err
	}
	if !b.changed && v.(Object)["type"] == "attachment" {
		b.changed = true
		_, b.err = b.r.Handle("amplifyConsent", b.decision)
	}
	return b.err
}
func TestWithdrawPermissionDuringAttachment(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	sample, post, _ := amplifyRig(t)
	r.st.Real.Items = sample.st.Demo.Items
	r.st.Real.People = sample.st.Demo.People
	p := Params{Live: true, Kind: "granted", Amplify: amplifyParams{Mode: "quote", Sources: []string{post.ID}, Quote: post.Text, Angle: "Which checks would you run first?", How: "Email"}}
	r.do(t, "amplifyConsent", p)
	r.do(t, "amplifyDraft", p)
	c := r.st.Real.Cards[0]
	p.Kind = "declined"
	bridge := &withdrawingBrowser{r: r, decision: p}
	r.Attach(bridge)
	r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
	r.Tick()
	n := (len(c.Image) + 384*1024 - 1) / (384 * 1024)
	final := r.settled(t, n)
	if !bridge.changed || bridge.err != nil || len(final.Cards) != 1 || final.Cards[0].Status != "failed" {
		t.Fatal("withdrawal was not respected", bridge.err)
	}
	for _, f := range r.frames {
		if f.Object["type"] != "attachment" {
			t.Fatal("action released after permission was withdrawn")
		}
	}
}
func TestDirectEditOnlyPhoneAndMac(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	r.Phone = &phoneSession{server: &phoneFixture{}}
	cases := []Card{{Memory: &memoryBinding{}}, {Trip: &tripBinding{}}, {Amplify: &amplifyBinding{}}, {FormatID: "sample"}}
	for _, c := range cases {
		c.Kind, c.ID, c.Rev, c.Day, c.Status = "message", id(), 1, day(r.clock), "review"
		r.st.Real.Cards = []Card{c}
		if phoneCard(c, r.clock.Location())["DirectEditOnly"] != true {
			t.Fatal("phone offered an unsupported revision")
		}
		if _, err := r.onPhone(r.Phone, companion.Request{Action: "revise", Day: c.Day, ID: c.ID, Rev: 1, Feedback: "Shorten"}); err == nil {
			t.Fatal("unsupported phone revision queued")
		}
		r.reject(t, "revise", Params{Live: true, ID: c.ID, Rev: 1, Feedback: "Shorten"})
		if len(r.busy) > 0 {
			t.Fatal("unsupported revision started a background job")
		}
	}
}
func TestDemoLinkedInDraftAccountIsolated(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	r.do(t, "workspace", Params{Live: true})
	r.do(t, "generate", Params{Title: "Why change the order of browser tests?", Summary: "Compare two ways to catch errors."})
	b := r.settled(t, 0)
	if len(b.Cards) == 0 || b.Cards[len(b.Cards)-1].Account != "Demo profile" {
		t.Fatal("demo draft inherited a live identity")
	}
}
