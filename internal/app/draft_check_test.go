package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reproduce a single insertion, a second reading, and a stop before submit.
// Real publisher and desktop commands, with a simulated browser and AI.
func TestDraftCheckStepFour(t *testing.T) {
	skipLegacyContract(t)
	r, p := thirdReplyStep(t)
	r.mu.Lock()
	card := r.st.Real.Cards[0]
	r.mu.Unlock()
	param := Params{Live: true, ID: card.ID, Rev: card.Rev}
	read := func() draftCheck {
		t.Helper()
		v, err := r.Handle("draftCheck", param)
		if err != nil {
			t.Fatal(err)
		}
		return v.(draftCheck)
	}
	const approved = "What happens at twice the load?"
	p.Evidence = `{"draft":"What happens at twice the load? EXTRA_SECRET","draftAlternate":"What happens at twice the load?","enteredByCircle":true,"insertions":1,"draftSource":"Draft.js text blocks","own":[{"text":"OTHER_CONTEXT"}]}`
	key := id()
	r.observe(key, r.job, p)
	r.model.request(t)
	pending := read()
	if len(pending.Readings) != 3 || pending.Readings[2].Action != "pending" {
		t.Fatal(pending)
	}
	r.model.finish <- `{"action":"stop","target":0,"reason":"draft_extra"}`
	if d := r.wire.expect(t, "publishDecision"); d["action"] != "wait" || d["id"] != key || d["target"] != 3 {
		t.Fatal(d)
	}
	p.Step++
	p.History = append(p.History, "wait")
	key = id()
	r.observe(key, r.job, p)
	r.model.request(t)
	r.model.finish <- `{"action":"stop","target":0,"reason":"draft_extra"}`
	d := r.wire.expect(t, "publishDecision")
	msg, _ := d["error"].(string)
	if d["action"] != "stop" || d["id"] != key || !strings.Contains(msg, "step 4") || !strings.Contains(msg, "extra text") {
		t.Fatal(d)
	}
	r.reply(Reply{Type: "result", Status: "error", ID: r.job, Account: r.account, Reason: msg})
	c := r.settled(t, 0).Cards[0]
	if c.Status != "failed" || c.Rev != card.Rev {
		t.Fatal(c.Status, c.Rev)
	}
	report := read()
	if report.Site != "x" || report.Format != "comment" || report.Approved != approved || len(report.Readings) != 4 {
		t.Fatal(report)
	}
	first, second, third, last := report.Readings[0], report.Readings[1], report.Readings[2], report.Readings[3]
	if first.Visible == nil || *first.Visible != "" || first.Action != "focus" || second.Action != "type" || second.EnteredByCircle ||
		third.Action != "wait" || third.FreshRead || !strings.Contains(third.Reason, "extra text") || pending.Readings[2].Action != "pending" ||
		last.Step != 4 || !last.FreshRead || last.Action != "stop" || last.Reason != third.Reason ||
		last.Visible == nil || *last.Visible != approved+" EXTRA_SECRET" || last.Alternate == nil || *last.Alternate != approved ||
		!last.EnteredByCircle || last.Insertions == nil || *last.Insertions != 1 || last.Source != "Draft.js text blocks" {
		t.Fatal(report)
	}
	body, _ := json.Marshal(report)
	if strings.Contains(string(body), "OTHER_CONTEXT") || strings.Contains(string(body), xReaderPost) {
		t.Fatal("copied surrounding page data")
	}
	page, err := r.Handle("state", Params{})
	var state struct{ DraftChecks map[string]int }
	if err != nil || json.Unmarshal(page.(json.RawMessage), &state) != nil || state.DraftChecks[c.ID] != 4 {
		t.Fatal("missing snapshot count")
	}
	trace, _ := json.Marshal(readLiveTail(t, r.approvalRig, 0))
	for _, data := range [][]byte{page.(json.RawMessage), trace, r.store.data} {
		if strings.Contains(string(data), "EXTRA_SECRET") || strings.Contains(string(data), "OTHER_CONTEXT") {
			t.Fatal("draft escaped the inspector")
		}
	}
	for _, bad := range []Params{{Live: false, ID: c.ID, Rev: c.Rev}, {Live: true, ID: c.ID, Rev: c.Rev + 1}, {Live: true, ID: "other", Rev: c.Rev},
		{Live: true, ID: c.ID, Rev: c.Rev, phone: &phoneSession{}}, {Live: true, ID: c.ID, Rev: c.Rev, telegram: &telegramPermit{}}} {
		r.reject(t, "draftCheck", bad)
	}
	r.do(t, "clearLog", Params{Live: true})
	r.reject(t, "draftCheck", param)
	if len(r.wire) != 0 {
		t.Fatal("inspection reached the browser")
	}
}

func TestDraftCheckScope(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"expiry", "account", "installation", "workspace", "revision", "approved", "confirmed", "new attempt", "clear while pending"} {
		t.Run(mode, func(t *testing.T) {
			r := newXReaderFixture(t)
			c := Card{ID: "inspect", Network: "x", Account: xReaderSelf, Status: "sending", Rev: 2, ApprovedHash: "original"}
			r.st.Real.Cards = []Card{c}
			job := &publishJob{id: "first", card: c, installation: fixtureInstall, brief: editor.PublishBrief{Body: "first"}}
			p := editor.PublishPage{Site: "x", Format: "image", Step: 1, Evidence: `{"draft":null,"own":[],"insertions":123,"draftSource":"untrusted label"}`}
			param := Params{Live: true, ID: c.ID, Rev: c.Rev}
			r.captureDraft(job, p)
			data, err := r.Handle("draftCheck", param)
			if err != nil {
				t.Fatal(err)
			}
			step := data.(draftCheck).Readings[0]
			if step.Visible != nil || step.Source != "" || step.Insertions != nil {
				t.Fatal(step)
			}
			switch mode {
			case "expiry":
				r.clock = r.clock.Add(draftCheckLifetime)
			case "account":
				r.st.Settings.XAccount = "other"
			case "installation":
				r.st.Settings.XInstallation = "new"
			case "workspace":
				r.st.Live = false
			case "revision":
				r.st.Real.Cards[0].Rev++
			case "approved":
				r.st.Real.Cards[0].ApprovedHash = "edited"
			case "confirmed":
				r.st.Real.Cards[0].Status = "confirmed"
			case "new attempt":
				job.id, job.brief.Body = "second", "follow-up"
				r.captureDraft(job, p)
				data, err = r.Handle("draftCheck", param)
				if err != nil || len(data.(draftCheck).Readings) != 1 || data.(draftCheck).Approved != "follow-up" {
					t.Fatal("stale follow-up reading")
				}
				return
			case "clear while pending":
				r.liveLog.clear()
				r.finishDraftCheck(job, p, editor.PublishDecision{Action: "stop", Reason: "draft_changed"}, "", "")
			}
			r.pruneDraftChecks()
			r.reject(t, "draftCheck", param)
			if len(r.liveLog.checks) > 0 {
				t.Fatal("inactive report retained")
			}
		})
	}
}

func TestDraftCheckLimit(t *testing.T) {
	r := newXReaderFixture(t)
	p := editor.PublishPage{Site: "x", Format: "comment", Step: 1, Evidence: `{"draft":"","own":[]}`}
	for i := 0; i <= draftCheckLimit; i++ {
		key := id()
		card := Card{ID: key, Network: "x", Account: xReaderSelf, Status: "failed", Rev: 1, ApprovedHash: "original"}
		r.st.Real.Cards = append(r.st.Real.Cards, card)
		r.captureDraft(&publishJob{id: key, card: card, installation: fixtureInstall}, p)
		r.clock = r.clock.Add(time.Second)
	}
	if len(r.liveLog.checks) != draftCheckLimit || r.liveLog.checks[r.st.Real.Cards[0].ID] != nil {
		t.Fatal("wrong capture eviction")
	}
}
