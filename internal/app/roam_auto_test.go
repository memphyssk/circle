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
	skipLegacyContract(t)
	a, _ := discussionApp(t)
	a.Link = nil
	connectDiscussionThreads(t, a)
	a.st.Settings.Auto = true
	if _, err := a.Handle("roamOptions", Params{Live: true, Enabled: true, Allow: false}); err != nil {
		t.Fatal(err)
	}
	if v := a.roamView(); v["Available"] != true || v["ThreadsReady"] != true || v["ThreadsLimited"] != false {
		t.Fatal("connected Threads should work without Chrome or a second opt-in", v)
	}
	at := a.now().Add(-time.Hour).Format(time.RFC3339)
	calls := mockDiscussionSearch(t, a, 200, `{"data":[{"id":"91234","username":"author","permalink":"https://www.threads.com/@author/post/xyz","text":"How do you check code review automation?","timestamp":"`+at+`"}]}`)
	a.mu.Lock()
	a.scheduleDiscussions(false)
	a.mu.Unlock()
	awaitRoam(t, a)
	l := a.st.Real.Roam
	if *calls == 0 || len(l.Items) != 1 || l.Items[0].Community != "Threads" || len(a.st.Real.Cards) != 0 || a.st.Settings.Threads.Daily {
		t.Fatalf("expected a Threads match without publishing or review cards, got %d searches and %+v", *calls, l)
	}
}

func TestDiscussionDeniedThreadsKeepsReddit(t *testing.T) {
	skipLegacyContract(t)
	a, w := discussionApp(t)
	connectDiscussionThreads(t, a)
	calls := mockDiscussionSearch(t, a, 403, `{"error":{"code":10}}`)
	scan := func() {
		t.Helper()
		if _, err := a.Handle("roamScan", Params{Live: true}); err != nil {
			t.Fatal(err)
		}
		awaitRoam(t, a)
	}
	now := a.now()
	scan()
	if v := a.roamView(); v["Available"] != true || v["ThreadsLimited"] != true || v["Message"] != "" {
		t.Fatal("expected quiet fallback to Reddit", v)
	}
	if l := a.st.Real.Roam; len(l.Items) != 1 || l.Items[0].Community != "r/tooling" || a.st.Settings.Threads.SearchRetry != now.Add(24*time.Hour).UnixMilli() {
		t.Fatalf("expected a Reddit match and one-day Threads backoff, got %+v", l)
	}
	before := len(w.messages)
	a.now = func() time.Time { return now.Add(4 * time.Hour) }
	scan()
	if *calls != 1 || len(w.messages) <= before {
		t.Fatalf("expected Reddit-only follow-up during backoff, got %d total Threads requests", *calls)
	}
	a.now = func() time.Time { return now.Add(24 * time.Hour) }
	scan()
	if *calls != 2 {
		t.Fatalf("expected a retry after the cooldown, got %d total requests", *calls)
	}
	connectDiscussionThreads(t, a)
	if a.st.Settings.Threads.SearchRetry != 0 || a.roamView()["ThreadsLimited"] != false {
		t.Fatal("reconnecting should clear the search cooldown")
	}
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
