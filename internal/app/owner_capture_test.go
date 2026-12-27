package app

import (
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCaptureReadOnlyAndExactAssociation")
}

func TestOwnerCaptureRetainsProfileAndChecksPostsWhenUnavailable(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCaptureRetainsProfileAndChecksPostsWhenUnavailable")
}

func TestOwnerCaptureStopsOnCancellationTakeoverOrChangedPair(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCaptureStopsOnCancellationTakeoverOrChangedPair")
}

func TestOwnerCaptureRejectsManualTargetAndDisabledWorkspace(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCaptureRejectsManualTargetAndDisabledWorkspace")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCapturePairedCommandsAndUnlink")
}

func TestOwnerCaptureCommandsDisabledInDemoOrPause(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestOwnerCaptureCommandsDisabledInDemoOrPause")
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
