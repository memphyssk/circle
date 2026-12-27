package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalRevisionAndAuthorComment")
}

func TestApprovalUncertainDeliveryNeverRetries(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalUncertainDeliveryNeverRetries")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalControls")
}

func TestApprovalSchedule(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalSchedule")
}

func TestApprovalObserver(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalObserver")
}

func TestApprovalDraftChecks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalDraftChecks")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalAdjustReturnsToReview")
}

func TestApprovalConcurrentClick(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestApprovalConcurrentClick")
}
