package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFeedIndependentNetworksAndRecovery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedIndependentNetworksAndRecovery")
}

func TestScheduledFeedRetriesAgentUnavailableWithoutSavingIntermediateScan(t *testing.T) {
	r := newFeedRig(t)
	base := r.transform
	attempts := 0
	r.transform = func(cmd Object, rp *Reply) {
		base(cmd, rp)
		if cmd["account"] != fixtureAccount {
			return
		}
		attempts++
		if attempts == 1 {
			rp.Scan.Partial = true
			rp.Scan.Stop = "agent unavailable"
		}
	}
	if err := r.scanFeedsFor(context.Background(), true, "linkedin", true); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("attempts %d", attempts)
	}
	if len(r.feed.scans) != 1 || r.feed.scans[0].Partial || r.feed.scans[0].Failed {
		t.Fatalf("scans %+v", r.feed.scans)
	}
}

func TestScheduledFeedRecordsFinalAgentUnavailableOnce(t *testing.T) {
	r := newFeedRig(t)
	base := r.transform
	r.transform = func(cmd Object, rp *Reply) {
		base(cmd, rp)
		if cmd["account"] == fixtureAccount {
			rp.Scan.Partial = true
			rp.Scan.Stop = "agent unavailable"
		}
	}
	if err := r.scanFeedsFor(context.Background(), true, "linkedin", true); err != nil {
		t.Fatal(err)
	}
	if len(r.feed.scans) != 1 || !r.feed.scans[0].Partial || !r.feed.scans[0].Failed {
		t.Fatalf("scans %+v", r.feed.scans)
	}
}
func TestFeedResumeHints(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedResumeHints")
}
func TestFeedAccountLossSuppressesRepeatedChecks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedAccountLossSuppressesRepeatedChecks")
}
func TestFeedBalancedView(t *testing.T) {
	r := newFeedRig(t)
	for i := 0; i < 502; i++ {
		o := readerPeerItem("post", r.clock)
		o.ID = fmt.Sprintf("id%d", i)
		o.Seen = r.clock.Add(time.Duration(i-502) * time.Minute).UnixMilli()
		o.URL = fmt.Sprintf("%s/status/%d", xReaderPeer, i+1)
		site := "x"
		if i == 0 {
			site = "linkedin"
			o.Profile = li + "in/peer/"
			o.URL = fixturePost
		}
		r.feed.posts[o.ID] = &feedPost{Observation: o, Site: site, Extra: &feedExtra{}}
	}
	next := r.clock.Add(time.Hour).UnixMilli()
	r.feed.posts["id1"].Retry = next
	r.feed.posts["id2"].Retry = next + 1
	v := r.feedView()
	posts := v["Posts"].([]Object)
	stats := v["Networks"].(map[string]*feedNetwork)
	if stats["x"].Retrying != 2 || stats["x"].NextRetry != next || stats["linkedin"].Retrying != 0 {
		t.Fatal("retry summary omitted older posts")
	}
	if len(posts) != 401 || posts[400]["Site"] != "linkedin" || stats["linkedin"].Total != 1 || stats["x"].Total != 501 {
		t.Fatal("LinkedIn missing after X burst")
	}
}
func TestFeedDiagnosticProjection(t *testing.T) {
	r := newFeedRig(t)
	const secret = "private-marker"
	r.Hello.Version = secret
	r.Hello.LinkedInState = secret
	r.feed.scans = []feedScan{
		{Owner: secret, Site: "linkedin", Stop: "LinkedIn check stopped. The agent page changed. " + secret, Partial: true, Lane: "relevant", Version: secret, Actual: secret, Tab: secret, Code: secret},
		{Owner: secret, Site: "x", Lane: "following", Stop: "X check stopped. Browser navigation stopped. Check sign-in or account verification.", Partial: true},
		{Owner: secret, Site: "x", Lane: secret, Stop: secret, Actual: secret},
		{Owner: secret, Site: secret, Lane: secret, Stop: secret, Actual: secret},
	}
	report := r.feedView()["Diagnostics"].(string)
	if strings.Contains(report, secret) || strings.Contains(report, xReaderSelf) || strings.Contains(report, fixtureAccount) || strings.Contains(report, "sign-in") || !strings.Contains(report, "unverified") || !strings.Contains(report, "changed") {
		t.Fatal(report)
	}
	if !json.Valid([]byte(report)) {
		t.Fatal("malformed report")
	}
}

type feedReportProbe struct {
	started chan []byte
	wait    chan struct{}
	stopped chan bool
}

func (p *feedReportProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	data, _ := io.ReadAll(req.Body)
	if req.URL.String() != "https://test-reports.up.railway.app/v1/feed" || req.Method != "POST" || req.Header.Get("Authorization") != "Bearer "+strings.Repeat("Z", 36) || req.Header.Get("Cookie") != "" {
		p.started <- nil
		return nil, fmt.Errorf("bad target")
	}
	p.started <- data
	select {
	case <-req.Context().Done():
		p.stopped <- true
		return nil, req.Context().Err()
	case <-p.wait:
	}
	return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}
func TestFeedReportingOptInIsolation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFeedReportingOptInIsolation")
}

func TestPartialLinkedInScanWithExcerpts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPartialLinkedInScanWithExcerpts")
}

func TestVerifiedWindowWithReadOnlyExcerpts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestVerifiedWindowWithReadOnlyExcerpts")
}

func TestDeepFeedRetryKeepsSuccessfulView(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeepFeedRetryKeepsSuccessfulView")
}

func TestDeepFeedRecoveryUsesDistinctSavedPosts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeepFeedRecoveryUsesDistinctSavedPosts")
}

func TestDeepFeedRecoveryKeepsOlderNonOverlappingRows(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeepFeedRecoveryKeepsOlderNonOverlappingRows")
}

func TestDeepXAdaptiveReadRequiresClearOwnerQueue(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeepXAdaptiveReadRequiresClearOwnerQueue")
}

func TestDeepXAdaptiveBothViewsUseSameQueueSnapshot(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDeepXAdaptiveBothViewsUseSameQueueSnapshot")
}

func TestXHomeRecoveryRequiresScheduledRouteMiss(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXHomeRecoveryRequiresScheduledRouteMiss")
}

func TestSharedXFeedRecoveryPausesBothLanes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSharedXFeedRecoveryPausesBothLanes")
}

func TestScheduledDecisionRetry(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestScheduledDecisionRetry")
}
