package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func fixtureOwnerCapture() Observation {
	return Observation{ID: "owner:" + fixtureAccount, Kind: "owner", Profile: fixtureAccount, URL: fixtureAccount, Author: "Alex Wu", Text: "Name: Alex Wu\nHeadline: Founder and software engineer\nAbout: I work on inclusive design."}
}
func fixtureOwnCapture() Observation {
	return Observation{Kind: "own", ID: fixturePost, URL: fixturePost, Author: "Alex Wu", Profile: fixtureAccount, Text: "I like to check the first release with a real user."}
}

func TestOwnerCaptureReadOnlyAndExactAssociation(t *testing.T) {
	skipLegacyContract(t)
	r, _ := newApprovalRig(t, true)
	r.st.Settings.Write = false
	own := fixtureOwnCapture()
	// An earlier feed check must not prevent a writing sample on the own pass.
	r.st.Real.Items = []Observation{own}
	r.transform = func(cmd Object, reply *Reply) {
		if cmd["type"] != "read" || cmd["account"] != fixtureAccount || cmd["installation"] != fixtureInstall || cmd["body"] != nil {
			t.Fatal("unexpected browser command")
		}
		reply.Status = "ok"
		switch cmd["source"] {
		case "owner":
			if cmd["url"] != fixtureAccount || cmd["limit"] != 1 {
				t.Fatal("wrong owner route")
			}
			reply.Items = []Observation{fixtureOwnerCapture()}
		case "own":
			if cmd["url"] != fixtureAccount+"recent-activity/all/" {
				t.Fatal("wrong writing route")
			}
			wrong := own
			wrong.Profile = li + "in/another/"
			wrong.Text = "Another author wrote this"
			wrong.ID = "different"
			bad := own
			bad.URL = li + "in/another/"
			bad.Text = "Not a post"
			bad.ID = "invalid"
			repost := own
			repost.Kind = "reshare"
			repost.URL = li + "feed/update/urn:li:activity:1357924680/"
			repost.ID = repost.URL
			repost.Text = "This is not original writing"
			reply.Items = []Observation{wrong, bad, repost, own, fixtureOwnerCapture()}
		default:
			t.Fatal("unexpected read source")
		}
	}
	if err := r.captureOwner(context.Background()); err != nil {
		t.Fatal(err)
	}
	b := r.settled(t, 2)
	if r.frames[0].Object["source"] != "owner" || r.frames[1].Object["source"] != "own" {
		t.Fatal("read sequence changed")
	}
	if b.Interview.Profile != fixtureAccount || b.Interview.Name != "Alex Wu" || b.Interview.Text != fixtureOwnerCapture().Text || b.Last["owner"] != r.clock.UnixMilli() {
		t.Fatal("missing verified profile")
	}
	if b.Samples != own.Text || len(b.Items) != 2 || len(b.People) != 0 || len(b.Cards) != 0 {
		t.Fatalf("owner evidence mixed with other data %+v %q", b.Items, b.Samples)
	}
	if len(b.ownerPosts()) != 1 || b.ownerPosts()[0].URL != own.URL {
		t.Fatal("missing authored writing sample")
	}
}

func TestOwnerCaptureRetainsProfileAndChecksPostsWhenUnavailable(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"empty", "unsupported", "foreign", "malformed", "mixed"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := newApprovalRig(t, true)
			old := "Name: Alex Wu\nHeadline: Earlier verified role"
			r.st.Real.ingestOwner(fixtureAccount, old, r.clock.Add(-24*time.Hour))
			r.st.Real.Last["owner"] = 12345
			r.st.Real.Samples = "Earlier sample"
			r.transform = func(cmd Object, x *Reply) {
				x.Status = "ok"
				if cmd["source"] == "own" {
					x.Items = []Observation{fixtureOwnCapture()}
					return
				}
				o := fixtureOwnerCapture()
				switch mode {
				case "empty":
					return
				case "unsupported":
					x.Status = "error"
					return
				case "foreign":
					o.Profile = li + "in/other/"
				case "malformed":
					o.Text = "Name: Alex Wu\nOther person: Untrusted"
				case "mixed":
					x.Items = []Observation{o, o}
					return
				}
				x.Items = []Observation{o}
			}
			if err := r.captureOwner(context.Background()); err != nil {
				t.Fatal(err)
			}
			b := r.settled(t, 2)
			if b.Interview.Text != old || b.Last["owner"] != 12345 || !strings.Contains(b.Samples, fixtureOwnCapture().Text) || !strings.Contains(b.Samples, "Earlier sample") {
				t.Fatal("lost usable evidence")
			}
		})
	}
}

func TestOwnerCaptureStopsOnCancellationTakeoverOrChangedPair(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"pause", "account", "install", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := newApprovalRig(t, true)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.transform = func(_ Object, x *Reply) {
				x.Status = "ok"
				x.Items = []Observation{fixtureOwnerCapture()}
				switch mode {
				case "pause":
					x.Status = "paused"
				case "account":
					r.reply(Reply{Type: "hello", Account: li + "in/other/", Installation: fixtureInstall})
				case "install":
					r.reply(Reply{Type: "hello", Account: fixtureAccount, Installation: "new"})
				case "cancel":
					cancel()
				}
			}
			if err := r.captureOwner(ctx); err == nil {
				t.Fatal("interruption ignored")
			}
			for _, f := range r.frames {
				if f.Object["type"] != "pause" && f.Object["source"] != "owner" {
					t.Fatal("continued after interruption")
				}
			}
			if r.st.Real.Interview.Text != "" || r.st.Real.Last["owner"] != 0 || mode == "pause" && !r.st.Paused {
				t.Fatal("wrong capture state")
			}
		})
	}
}

func TestOwnerCaptureRejectsManualTargetAndDisabledWorkspace(t *testing.T) {
	skipLegacyContract(t)
	for _, live := range []bool{true, false} {
		r, _ := newApprovalRig(t, live)
		if err := r.read(context.Background(), "owner", li+"in/other/"); err == nil {
			t.Fatal("accepted a different profile")
		}
		if live {
			r.st.Paused = true
		}
		if err := r.captureOwner(context.Background()); err == nil || len(r.frames) > 0 {
			t.Fatal("read while paused or in demo")
		}
	}
}

func ownerFixtureRead(cmd Object, reply *Reply) {
	reply.Status = "ok"
	switch cmd["source"] {
	case "owner":
		reply.Items = []Observation{fixtureOwnerCapture()}
	case "own":
		reply.Items = []Observation{fixtureOwnCapture()}
	}
}

// The editor's default HTTP transport is replaced only in this serial test.
// No request can leave this process, even for an unexpected route.
type ownerHTTPFixture struct{ calls int }

func (f *ownerHTTPFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	defer req.Body.Close()
	data, err := io.ReadAll(req.Body)
	s := string(data)
	if err != nil || req.Method != "POST" || req.URL.String() != "https://api.openai.com/v1/responses" ||
		!strings.Contains(s, "owner_interview") || !strings.Contains(s, "inclusive design") ||
		!strings.Contains(s, fixtureOwnCapture().Text) || strings.Contains(s, "X private sample") {
		return nil, errors.New("unexpected provider route or evidence")
	}
	const out = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"Summary\":\"Your writing and profile both highlight inclusive design.\",\"Insights\":[]}"}]}]}`
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out))}, nil
}

func TestOwnerCapturePairedCommandsAndUnlink(t *testing.T) {
	skipLegacyContract(t)
	prev := http.DefaultTransport
	fake := new(ownerHTTPFixture)
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = prev })
	r, p := newApprovalRig(t, true)
	r.transform = ownerFixtureRead
	r.st.Settings.AIKey = "synthetic"
	r.st.Real.XSamples = "X private sample"
	r.reply(Reply{Type: "hello", Account: fixtureAccount, Installation: fixtureInstall, Version: "0.10.0"})
	pair := Params{Live: true, Account: fixtureAccount}
	r.do(t, "pair", pair)
	b := r.settled(t, 2)
	if !b.ownerReady() || b.Interview.Profile != fixtureAccount || fake.calls != 0 {
		t.Fatal("pair did not build local evidence first")
	}
	r.do(t, "pair", pair)
	r.settled(t, 2) // ready, so no duplicate background job
	r.do(t, "captureOwner", p)
	b = r.settled(t, 4)
	if !b.ownerReady() || len(b.ownerPosts()) != 1 {
		t.Fatal("manual refresh duplicated or lost the writing sample")
	}
	r.do(t, "analyzeOwner", p)
	b = r.settled(t, 4)
	if fake.calls != 0 || b.Interview.DeepAt != 0 {
		t.Fatal("writer ran before deeper analysis was enabled")
	}
	r.st.Real.Interview.Deep = true
	r.do(t, "analyzeOwner", p)
	b = r.settled(t, 4)
	if fake.calls != 1 || b.Interview.DeepAt != r.clock.UnixMilli() || b.Interview.Reading.Summary == "" {
		t.Fatalf("manual analysis missing after %d requests, last entry %v", fake.calls, b.History[0])
	}
	r.do(t, "captureOwner", p)
	b = r.settled(t, 6)
	if fake.calls != 1 || b.Interview.Reading.Summary == "" {
		t.Fatal("re-read invalidated or repeated identical analysis")
	}
	for _, f := range r.frames {
		if f.Object["type"] != "read" {
			t.Fatal("unexpected browser write")
		}
	}
	r.do(t, "unlink", p)
	r.reject(t, "captureOwner", p)
	b = r.settled(t, 6)
	if b.ownerReady() || b.Interview.Text != "" || b.Interview.Reading.Summary != "" || b.Samples != "" || len(b.Items) > 0 || b.Last["owner"] != 0 || b.Last["own"] != 0 || b.XSamples != "X private sample" {
		t.Fatal("unlink did not isolate and clear owner evidence")
	}
}

func TestOwnerCaptureCommandsDisabledInDemoOrPause(t *testing.T) {
	skipLegacyContract(t)
	for _, live := range []bool{false, true} {
		r, p := newApprovalRig(t, live)
		r.st.Paused = live
		r.reject(t, "captureOwner", p)
		r.reject(t, "analyzeOwner", p)
		r.settled(t, 0)
	}
}

func TestOwnerCaptureScheduledCatchup(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		age           time.Duration
		capture       bool
	}{
		{"no evidence", "0.10.0", 0, true},
		{"six days", "0.10.0", 6 * 24 * time.Hour, false},
		{"seven days", "0.10.0", 7 * 24 * time.Hour, true},
		{"old extension", "0.9.0", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newApprovalRig(t, true)
			r.reply(Reply{Type: "hello", Account: fixtureAccount, Installation: fixtureInstall, Version: tc.version})
			r.st.Settings.Auto = true
			r.transform = ownerFixtureRead
			prev := r.clock.Add(-tc.age)
			if tc.age > 0 {
				r.st.Real.Items = []Observation{fixtureOwnCapture()}
				r.st.Real.ingestOwner(fixtureAccount, fixtureOwnerCapture().Text, prev)
				r.st.Real.recordInterview(prev)
				r.st.Real.Last["owner"] = prev.UnixMilli()
				if !r.st.Real.ownerReady() {
					t.Fatal("invalid fixture")
				}
			}
			r.st.Real.Last["daily"] = r.clock.Add(-time.Hour).UnixMilli()
			r.st.Real.Last["waitingLinkedIn"] = r.st.Real.Last["daily"]
			want := []string{"feed", "notifications", "own"}
			if tc.capture {
				want = []string{"owner", "own", "feed", "notifications"}
			}
			r.Tick()
			b := r.settled(t, len(want))
			for i, src := range want {
				if r.frames[i].Object["source"] != src || r.frames[i].Object["type"] != "read" {
					t.Fatalf("unexpected frame %d, expected read %s", i, src)
				}
			}
			if tc.capture && (!b.ownerReady() || b.Last["owner"] != r.clock.UnixMilli()) {
				t.Fatal("scheduler missed profile refresh")
			}
			r.Tick()
			r.settled(t, len(want))
		})
	}
}
