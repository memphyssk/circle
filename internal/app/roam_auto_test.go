package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Connect through the same account flow as the UI with daily publishing off.
func connectDiscussionThreads(t *testing.T, a *Engine) {
	t.Helper()
	a.threadsClient.Transport = &threadsTransport{t: t, profile: `{"id":"12345","username":"circle.test"}`}
	if _, err := a.Handle("threadsConnect", Params{Live: true, Secret: testThreadsSecret}); err != nil {
		t.Fatal(err)
	}
}

func mockDiscussionSearch(t *testing.T, a *Engine, status int, body string) *int {
	t.Helper()
	calls := 0
	a.threadsClient.Transport = overnightHTTP(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.Host != "graph.threads.com" || req.URL.Path != "/v1.0/keyword_search" ||
			req.URL.Query().Get("q") == "" || req.Header.Get("Authorization") != "Bearer "+testThreadsSecret {
			t.Error("expected a read-only public topic search")
		}
		calls++
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})
	return &calls
}

func TestDiscussionConnectedThreadsWithoutOptIn(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionConnectedThreadsWithoutOptIn")
}

func TestDiscussionDeniedThreadsKeepsReddit(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDiscussionDeniedThreadsKeepsReddit")
}

func TestDiscussionEmptyThreadsResultIsNotDenial(t *testing.T) {
	a, _ := discussionApp(t)
	a.Link = nil
	connectDiscussionThreads(t, a)
	calls := mockDiscussionSearch(t, a, 200, `{"data":[]}`)
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	if *calls == 0 || a.st.Settings.Threads.SearchRetry != 0 || a.roamView()["Available"] != true {
		t.Fatal("empty pages should leave connected Threads available")
	}
}

func TestDiscussionLegacyNoticeAndThreadsOnlyRetry(t *testing.T) {
	a, _ := discussionApp(t)
	a.Link = nil
	connectDiscussionThreads(t, a)
	a.st.Settings.Auto = true
	a.st.Real.Roam.Message = "Reddit paused. Public Threads search needs Meta approval and a token with threads_basic and threads_keyword_search."
	if got := a.roamView()["Message"]; got != "Reddit paused." {
		t.Fatalf("old setup prompt still visible or lost other notices: %v", got)
	}
	calls := mockDiscussionSearch(t, a, 403, `{"error":{"code":10}}`)
	if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	awaitRoam(t, a)
	at := a.now().Add(24 * time.Hour)
	if v := a.roamView(); v["Available"] != false || v["ThreadsLimited"] != true || v["Next"] != nextDiscussion(a.st.Real.Roam.Last, at).UnixMilli() {
		t.Fatal("expected the next eligible check without a setup prompt", v)
	}
	if _, err := a.Handle("roamScan", Params{Live: true}); err == nil || *calls != 1 {
		t.Fatal("manual check bypassed the search cooldown")
	}
}
