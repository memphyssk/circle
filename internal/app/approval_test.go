package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	fixtureAccount = li + "in/circle-fixture/"
	fixtureInstall = "00000000-0000-4000-8000-000000000001"
	fixturePost    = li + "feed/update/urn:li:activity:1234567890/"
)

// Serialize every write so tests can inspect the last durable state separately
// from the live engine and simulate interrupted writes at specific transitions.
type approvalDB struct {
	mu       sync.Mutex
	data     []byte
	fail     string
	failures int
}

func (d *approvalDB) Load(v any) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return json.Unmarshal(d.data, v)
}

func (d *approvalDB) Save(v any) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if cards := v.(*State).Real.Cards; len(cards) > 0 && d.fail != "" && cards[0].Status == d.fail {
		d.failures++
		return errors.New("simulated storage error")
	}
	data, err := json.Marshal(v)
	if err == nil {
		d.data = data
	}
	return err
}

type approvalFrame struct {
	Object
	persisted Card
}

type approvalRig struct {
	*Engine
	store     *approvalDB
	frames    []approvalFrame
	transform func(Object, *Reply)
	clock     time.Time
}

func (r *approvalRig) reply(v Reply) {
	raw, _ := json.Marshal(v)
	r.Incoming(raw)
}

// All browser I/O terminates here. Capture the durable intent before responding.
func (r *approvalRig) Send(v any) error {
	cmd := v.(Object)
	if cmd["type"] == "navigator" {
		return nil // Capability broadcasts are independent of approval commands.
	}
	var saved State
	if err := r.store.Load(&saved); err != nil {
		return err
	}
	f := approvalFrame{Object: cmd}
	if cards := saved.board().Cards; len(cards) > 0 {
		f.persisted = cards[0]
	}
	r.mu.Lock()
	r.frames = append(r.frames, f)
	// This sender simulates the entire external publication, including
	// the agent's final authorization. publisher_test.go exercises that
	// authorization through the real request and response path.
	r.mu.Unlock()
	if cmd["type"] == "attachment" || cmd["type"] == "pause" {
		return nil
	}
	resp := Reply{Type: "result", ID: cmd["id"].(string), Account: fixtureAccount, URL: fixturePost, Status: "confirmed"}
	if r.transform != nil {
		r.transform(cmd, &resp)
	}
	r.mu.Lock()
	if cmd["judgment"] == true && r.publisher != nil && r.publisher.id == resp.ID && resp.Status == "confirmed" {
		r.publisher.verifiedURL = resp.URL
		r.publisher.verifiedReceipt = resp.Receipt
	}
	r.mu.Unlock()
	r.reply(resp)
	return nil
}

func (r *approvalRig) do(t *testing.T, method string, p Params) {
	t.Helper()
	if _, err := r.Handle(method, p); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func (r *approvalRig) reject(t *testing.T, method string, p Params) {
	t.Helper()
	if _, err := r.Handle(method, p); err == nil {
		t.Fatalf("%s unexpectedly succeeded", method)
	}
}

func (r *approvalRig) settled(t *testing.T, frames int) Board {
	t.Helper()
	limit := time.Now().Add(4 * time.Second)
	for {
		r.mu.Lock()
		if len(r.busy) == 0 && r.active == "" {
			defer r.mu.Unlock()
			if len(r.frames) != frames {
				t.Fatalf("got %d browser frames, wanted %d", len(r.frames), frames)
			}
			var snapshot State
			if err := r.store.Load(&snapshot); err != nil {
				t.Fatal(err)
			}
			return *snapshot.board()
		}
		r.mu.Unlock()
		if time.Now().After(limit) {
			t.Fatal("engine did not finish")
		}
		time.Sleep(time.Millisecond)
	}
}

func (r *approvalRig) check(t *testing.T, status string, frames int) Card {
	t.Helper()
	r.Tick()
	b := r.settled(t, frames)
	if len(b.Cards) != 1 || b.Cards[0].Status != status {
		t.Fatalf("expected one %s card, got %+v", status, b.Cards)
	}
	return b.Cards[0]
}

func newApprovalRig(t *testing.T, live bool, cards ...Card) (*approvalRig, Params) {
	t.Helper()
	now := time.Now()
	now = time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, time.Local)
	s := State{Version: 1, Live: live, Settings: Config{Posts: 1}}
	p := Params{Live: live}
	if len(cards) > 0 {
		if err := s.board().add(cards[0], now); err != nil {
			t.Fatal(err)
		}
		p.ID = s.board().Cards[0].ID
		p.Rev = 1
	}
	db := &approvalDB{}
	if err := db.Save(&s); err != nil {
		t.Fatal(err)
	}
	a, err := New(db, func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	r := &approvalRig{Engine: a, store: db, clock: now}
	a.now = func() time.Time { return r.clock }
	a.Attach(r)
	r.reply(Reply{Type: "hello", Account: fixtureAccount, Installation: fixtureInstall})
	if live {
		r.do(t, "pair", Params{Live: true, Account: fixtureAccount})
		r.do(t, "options", Params{Live: true, Posts: 1, Write: true})
	}
	return r, p
}

func approvalPost() Card {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	return Card{Kind: "post", Title: "Test post", Body: "A closer look at accessibility.", Alt: "One pixel", Image: png,
		Comment: "Source https://example.org/article", URL: "https://example.org/article", Account: fixtureAccount, Name: "Your LinkedIn profile"}
}

func TestApprovalRevisionAndAuthorComment(t *testing.T) {
	skipLegacyContract(t)
	post := approvalPost()
	r, original := newApprovalRig(t, true, post)
	p := original
	p.Body, p.Alt, p.Comment, p.Feedback = "Updated post.", post.Alt, post.Comment, "Keep it short."
	r.do(t, "edit", p)
	r.reject(t, "approve", original)
	edited := r.check(t, "review", 0)
	if edited.Rev != 2 || edited.Body != p.Body || edited.Feedback != p.Feedback {
		t.Fatalf("edit lost: %+v", edited)
	}
	p.Rev = edited.Rev
	r.do(t, "approve", p)
	done := r.check(t, "confirmed", 3)
	r.reject(t, "approve", p)
	r.check(t, "confirmed", 3)
	img, publish, comment := r.frames[0], r.frames[1], r.frames[2]
	for i, f := range r.frames {
		if f.Object["account"] != fixtureAccount || f.Object["installation"] != fixtureInstall || f.persisted.hash() != done.ApprovedHash || f.persisted.ApprovedHash != done.ApprovedHash {
			t.Fatalf("unbound frame %d", i)
		}
	}
	if img.persisted.Status != "sending" || img.Object["type"] != "attachment" || img.Object["id"] != publish.Object["id"] || img.Object["chunk"] != base64.StdEncoding.EncodeToString(post.Image) {
		t.Fatal("wrong attachment")
	}
	if publish.persisted.Status != "sending" || publish.Object["type"] != "execute" || publish.Object["kind"] != "post" || publish.Object["audience"] != "public" || publish.Object["body"] != edited.Body || publish.Object["imageSHA256"] != digest(post.Image) || publish.Object["altText"] != post.Alt {
		t.Fatal("post differed from approved preview")
	}
	if comment.persisted.Status != "linking" || comment.persisted.Permalink != fixturePost || done.Permalink != fixturePost || comment.Object["id"] == publish.Object["id"] || comment.Object["kind"] != "comment" || comment.Object["author"] != fixtureAccount || comment.Object["url"] != fixturePost || comment.Object["targetText"] != edited.Body || comment.Object["body"] != edited.Comment {
		t.Fatal("author comment lost its verified post target")
	}
}

func TestApprovalUncertainDeliveryNeverRetries(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		name, kind, status string
		frames             int
		change             func(*Reply)
	}{
		{"account changed", "post", "unknown", 2, func(x *Reply) { x.Account = li + "in/other/" }},
		{"missing permalink", "post", "unknown", 2, func(x *Reply) { x.URL = "" }},
		{"provider uncertain", "post", "unknown", 2, func(x *Reply) { x.Status = "unknown" }},
		{"post rejected", "post", "failed", 2, func(x *Reply) { x.Status = "error" }},
		{"comment rejected", "comment", "partial", 3, func(x *Reply) { x.Status = "error" }},
		{"different thread", "comment", "unknown", 3, func(x *Reply) { x.URL = li + "feed/update/urn:li:activity:9876543210/" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := newApprovalRig(t, true, approvalPost())
			r.transform = func(cmd Object, x *Reply) {
				if cmd["kind"] == tc.kind {
					tc.change(x)
				}
			}
			r.do(t, "approve", p)
			c := r.check(t, tc.status, tc.frames)
			if tc.kind == "comment" && c.Permalink != fixturePost {
				t.Fatal("published post lost")
			}
			r.reject(t, "approve", p)
			r.check(t, tc.status, tc.frames)
			if tc.status != "failed" {
				r.do(t, "reconcile", p)
				r.check(t, "closed", tc.frames)
			}
		})
	}
}

func TestApprovalStorageAndRestart(t *testing.T) {
	for _, tc := range []struct {
		fail, after, restart string
		frames               int
	}{
		{"sending", "approved", "approved", 0},
		{"linking", "partial", "partial", 2},
		{"confirmed", "linking", "unknown", 3},
		{"unknown", "sending", "unknown", 2},
	} {
		t.Run(tc.fail, func(t *testing.T) {
			r, p := newApprovalRig(t, true, approvalPost())
			r.store.fail = tc.fail
			if tc.fail == "unknown" {
				r.transform = func(_ Object, x *Reply) { x.Status = "unknown" }
			}
			r.do(t, "approve", p)
			r.check(t, tc.after, tc.frames)
			r.check(t, tc.after, tc.frames)
			r.store.mu.Lock()
			failed := r.store.failures
			r.store.mu.Unlock()
			if failed == 0 {
				t.Fatal("storage failure was never exercised")
			}
			var saved State
			if err := r.store.Load(&saved); err != nil {
				t.Fatal(err)
			}
			// Reopen an independent copy of the last successful commit.
			copyDB := &approvalDB{}
			if err := copyDB.Save(&saved); err != nil {
				t.Fatal(err)
			}
			next, err := New(copyDB, func(string, any) {})
			if err != nil {
				t.Fatal(err)
			}
			if got := next.st.Real.Cards[0].Status; got != tc.restart {
				t.Fatalf("after restart got %s, want %s", got, tc.restart)
			}
		})
	}
}

func TestApprovalControls(t *testing.T) {
	skipLegacyContract(t)
	for _, scenario := range []string{"demo", "wrong workspace", "paused", "writes disabled", "account changed", "installation changed", "disconnected", "denied"} {
		t.Run(scenario, func(t *testing.T) {
			r, p := newApprovalRig(t, scenario != "demo", approvalPost())
			expected := "review"
			switch scenario {
			case "demo":
				r.do(t, "approve", p)
				r.reject(t, "read", Params{Source: "feed"})
				expected = "simulated"
			case "wrong workspace":
				p.Live = false
			case "paused":
				r.do(t, "pause", p)
			case "writes disabled":
				r.do(t, "options", Params{Live: true, Posts: 1})
			case "account changed":
				r.reply(Reply{Type: "hello", Account: li + "in/other/", Installation: fixtureInstall})
			case "installation changed":
				r.reply(Reply{Type: "hello", Account: fixtureAccount, Installation: "different"})
			case "disconnected":
				r.Disconnected()
			case "denied":
				r.do(t, "deny", p)
				expected = "denied"
			}
			r.reject(t, "approve", p)
			r.check(t, expected, 0)
		})
	}
}

func TestApprovalSchedule(t *testing.T) {
	skipLegacyContract(t)
	for _, scenario := range []string{"due", "canceled", "expired", "image changed", "comment changed", "writes disabled", "account changed", "paused"} {
		t.Run(scenario, func(t *testing.T) {
			post := approvalPost()

			r, p := newApprovalRig(t, true, post)
			p.At = r.clock.Add(30 * time.Minute).UnixMilli()
			p.Body, p.Alt, p.Comment = post.Body, post.Alt, post.Comment
			r.do(t, "edit", p)
			p.Rev++
			r.do(t, "approve", p)
			r.check(t, "approved", 0)
			switch scenario {
			case "canceled":
				r.do(t, "cancel", p)
			case "writes disabled":
				r.do(t, "options", Params{Live: true, Posts: 1})
			case "account changed":
				r.reply(Reply{Type: "hello", Account: li + "in/other/", Installation: fixtureInstall})
			case "paused":
				r.do(t, "pause", p)
			}
			r.mu.Lock()
			r.clock = time.UnixMilli(p.At)
			switch scenario {
			case "expired":
				r.clock = r.clock.Add(11 * time.Minute)
			case "image changed":
				r.st.Real.Cards[0].Image = []byte("edited")
			case "comment changed":
				r.st.Real.Cards[0].Comment = "https://example.net/substitution"
			}
			r.mu.Unlock()
			switch scenario {
			case "due":
				r.check(t, "confirmed", 3)
			case "account changed", "paused":
				r.check(t, "approved", 0)
			default:
				c := r.check(t, "review", 0)
				if c.ApprovedHash != "" || c.Rev <= p.Rev {
					t.Fatal("stale authorization retained")
				}
				r.reject(t, "approve", p)
			}
		})
	}
}

func TestApprovalObserver(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	o := Observation{ID: "example", Kind: "post", Author: "Alex Test", Profile: li + "in/alex-test/", URL: fixturePost, Text: "Accessibility testing improves software."}
	r.do(t, "person", Params{Live: true, Name: o.Author, Profile: o.Profile, Note: "Saved by hand"})
	r.transform = func(cmd Object, x *Reply) {
		if cmd["type"] == "read" {
			x.Status = "ok"
			x.Items = []Observation{o, o}
		}
	}
	for i := 1; i <= 2; i++ {
		r.do(t, "read", Params{Live: true, Source: "feed"})
		b := r.settled(t, i)
		if len(b.Items) != 1 || len(b.People) != 1 || b.People[0].Note != "Saved by hand" {
			t.Fatal("duplicate observation or overwritten contact")
		}
	}
	r.do(t, "suggest", Params{Live: true, ID: o.ID})
	c := r.check(t, "review", 2)
	if c.Kind != "comment" || c.Target != o.Text || c.URL != o.URL || c.Name != o.Author {
		t.Fatal("lost observation identity")
	}
	p := Params{Live: true, ID: c.ID, Rev: c.Rev}
	r.do(t, "approve", p)
	r.check(t, "confirmed", 3)
	sent := r.frames[2].Object
	if sent["kind"] != "comment" || sent["author"] != o.Author || sent["targetText"] != o.Text || sent["url"] != o.URL || sent["body"] != c.Body {
		t.Fatal("observer comment target changed")
	}
}

func TestApprovalDraftChecks(t *testing.T) {
	skipLegacyContract(t)
	post := approvalPost()
	r, p := newApprovalRig(t, true, post)
	for _, edit := range []struct{ body, alt, comment string }{
		{"Read https://example.net", post.Alt, ""},
		{post.Body, "", post.Comment},
		{post.Body, post.Alt, "https://"},
		{post.Body, post.Alt, "@someone https://example.net"},
		{post.Body, post.Alt, strings.Repeat("x", 1250) + " https://example.net"},
	} {
		p.Body, p.Alt, p.Comment = edit.body, edit.alt, edit.comment
		r.reject(t, "edit", p)
	}
	if got := r.check(t, "review", 0); got.Rev != p.Rev || got.Body != post.Body {
		t.Fatal("invalid edit was committed")
	}
	for _, url := range []string{"", li + "feed/", "https://example.org/"} {
		r, p := newApprovalRig(t, true, Card{Kind: "comment", Account: fixtureAccount, Body: "A good point.", URL: url, Target: "A post", Name: "Alex Test"})
		r.reject(t, "approve", p)
		r.check(t, "review", 0)
	}
}

func TestApprovalDailyLimits(t *testing.T) {
	r, p := newApprovalRig(t, true, approvalPost())
	r.do(t, "deny", p)
	b := r.check(t, "denied", 0)
	ledger := Board{Cards: []Card{b}}
	if ledger.add(approvalPost(), r.clock) == nil {
		t.Fatal("duplicate suggestion admitted")
	}
	for i := 2; i <= 20; i++ {
		c := approvalPost()
		if i > 4 {
			c.Kind = "comment"
		}
		c.Target = fmt.Sprintf("Example %d", i)
		if err := ledger.add(c, r.clock); err != nil {
			t.Fatal(err)
		}
		if got := ledger.Cards[i-1].Slot; got != i {
			t.Fatalf("slot %d reused as %d", i, got)
		}
		if i == 4 {
			c.Target = "fifth post"
			if ledger.add(c, r.clock) == nil {
				t.Fatal("fifth post admitted")
			}
		}
	}
	extra := Card{Kind: "comment", Target: "extra"}
	if ledger.add(extra, r.clock) == nil {
		t.Fatal("denied slot was reused")
	}
	if err := ledger.add(extra, r.clock.AddDate(0, 0, 1)); err != nil || ledger.Cards[20].Slot != 1 {
		t.Fatal("new day did not reset the cap")
	}
}

func TestApprovalAdjustReturnsToReview(t *testing.T) {
	skipLegacyContract(t)
	post := approvalPost()
	post.Body = "Design for everyone.\n\nWhat are your thoughts?"
	post.Comment = ""
	r, p := newApprovalRig(t, true, post)
	p.Feedback = "No question"
	r.do(t, "revise", p)
	updated := r.check(t, "review", 0)
	if updated.ID != p.ID || updated.Rev != p.Rev+1 || updated.Body != "Design for everyone." || updated.Feedback != p.Feedback || updated.Comment != "" || updated.Slot != 1 {
		t.Fatalf("revision lost its original slot or requested edits: %+v", updated)
	}
	r.reject(t, "approve", p)
	p.Rev = updated.Rev
	r.do(t, "approve", p)
	r.check(t, "confirmed", 2)
	if r.frames[1].Object["body"] != updated.Body {
		t.Fatal("old text was published")
	}
}

func TestApprovalConcurrentClick(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true, approvalPost())
	results := make(chan error, 8)
	for i := 0; i < cap(results); i++ {
		go func() { _, err := r.Handle("approve", p); results <- err }()
	}
	accepted := 0
	for i := 0; i < cap(results); i++ {
		if <-results == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("%d approvals accepted, wanted one", accepted)
	}
	r.check(t, "confirmed", 3)
}
