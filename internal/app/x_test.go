package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	xReaderSelf      = "https://x.com/circle_reader"
	xReaderPeer      = "https://x.com/reader_b"
	xReaderPost      = xReaderPeer + "/status/12345"
	xReaderPublished = xReaderSelf + "/status/28700"
)

func newXReaderFixture(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := newApprovalRig(t, true)
	r.st.Settings.XInstallation = fixtureInstall
	r.st.Settings.XAccount = xReaderSelf
	r.st.Settings.XWrite = true
	r.reply(Reply{Type: "hello", Account: fixtureAccount, XAccount: xReaderSelf, Installation: fixtureInstall})
	r.transform = func(cmd Object, resp *Reply) {
		resp.Account = cmd["account"].(string)
		if cmd["type"] == "read" {
			resp.Status = "ok"
			return
		}
		if cmd["kind"] == "comment" {
			resp.URL = xReaderSelf + "/status/80000"
			resp.Receipt = cmd["url"].(string)
		} else {
			resp.URL = xReaderPublished
		}
	}
	return r
}

func readerPeerItem(kind string, now time.Time) Observation {
	item := Observation{Kind: kind, Author: "Bailey", Profile: xReaderPeer, Text: "I work on accessible design.", URL: xReaderPost, Public: true, Date: now.Add(-time.Hour).Format(time.RFC3339)}
	if kind == "profile" || kind == "following" || kind == "follower" {
		item.Public = false
		item.URL = xReaderPeer
		item.Date = ""
	}
	item.ID = kind + ":" + item.URL
	return item
}
func TestXReaderCanonicalIdentity(t *testing.T) {
	for _, s := range []string{"reader_b", "@Reader_B", " HTTPS://X.COM/Reader_b/ ", xReaderPeer} {
		if normalizeXProfile(s) != xReaderPeer {
			t.Errorf("did not normalize %q", s)
		}
	}
	for _, s := range []string{"", "/name", "@@name", "@K", "https://x.com/@name", "https://x.com/?q", "https://x.com/name/?", "https://x.com@elsewhere.com/name", "http://x.com/name", "https://www.x.com/name", "https://x.com/name//", "@home", "notifications", "@sTaTuS", "hashtag", "I", "a234567890123456", "https://x.com/name%2F", "https://x.com/../a", "a+b", xReaderPost, fixtureAccount} {
		if normalizeXProfile(s) != "" {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{xReaderPost + "/", xReaderPost + "?", xReaderPost + "/photo/1", xReaderPeer + "/status/-5", xReaderPeer + "/status/" + strings.Repeat("9", 23), xReaderSelf + "/status/12345", fixturePost} {
		if xOwnedStatus(s, xReaderPeer) {
			t.Errorf("accepted wrong status %q", s)
		}
	}
}

func TestXReaderSessionTransitions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderSessionTransitions")
}

func TestXReaderProvidersDoNotShareAuthority(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderProvidersDoNotShareAuthority")
}

func TestXReaderFollowingFollowersAndStarChecks(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderFollowingFollowersAndStarChecks")
}

func TestXReaderCoalescesStatusesAndRevokesChangedDraft(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderCoalescesStatusesAndRevokesChangedDraft")
}

func TestXReaderOnlyOwnPublicSamples(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderOnlyOwnPublicSamples")
}

func TestXReaderRejectsUnverifiedEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderRejectsUnverifiedEvidence")
}

func TestXReaderDropsMismatchedOrInterruptedResults(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderDropsMismatchedOrInterruptedResults")
}

func TestXReaderSeparateRetention(t *testing.T) {
	b := Board{}
	for i := 0; i < 2010; i++ {
		for _, url := range []string{fixturePost, xReaderPost} {
			b.Items = append(b.Items, Observation{ID: fmt.Sprint(i), URL: url})
		}
	}
	b.trimEvidence()
	if len(b.Items) != 4000 || b.Items[0].ID != "10" || b.Items[1].ID != "10" || b.Items[3999].ID != "2009" {
		t.Fatal("networks evicted each other's history")
	}
}

// Exercise the transport with the same in-flight approval as dispatch.
func stageXReaderApproval(r *approvalRig, c *Card) {
	c.ID = id()
	c.Day = day(r.clock)
	c.Status = "sending"
	c.ApprovedHash = c.hash()
	r.st.Real.Cards = []Card{*c}
}
func TestXReaderConfirmedPostAndSourceReply(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderConfirmedPostAndSourceReply")
}

func TestXReaderReplyReceipts(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestXReaderReplyReceipts")
}

// One extension serves both sites. Simulate a slow read, approve a post during
// that read, and verify neither a second read nor a write can interleave.
func TestXReaderSerializesAcrossProviders(t *testing.T) {
	r := newXReaderFixture(t)
	post := approvalPost()
	post.Network, post.Account, post.Name = "x", xReaderSelf, "Your X account"
	post.Body, post.Comment = "Can you check out with just the keyboard?", post.URL
	if err := r.st.Real.add(post, r.clock); err != nil {
		t.Fatal(err)
	}
	card := r.st.Real.Cards[0]
	entered, release := make(chan struct{}), make(chan struct{})
	normal := r.transform
	r.transform = func(cmd Object, response *Reply) {
		if cmd["type"] == "read" {
			select {
			case <-entered:
			default:
				close(entered)
			}
			<-release
		}
		normal(cmd, response)
	}
	func() {
		defer close(release)
		p := Params{Live: true, Source: "feed"}
		r.do(t, "readX", p)
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("read never started")
		}
		r.reject(t, "read", p)
		r.reject(t, "readX", p)
		r.do(t, "approve", Params{Live: true, ID: card.ID, Rev: card.Rev})
		r.Tick()
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.frames) != 1 || r.frames[0].Object["type"] != "read" || r.st.Real.Cards[0].Status != "approved" {
			t.Fatal("approval overtook active read")
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		r.mu.Lock()
		finished := !r.busy["readX"]
		r.mu.Unlock()
		if finished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("read did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	done := r.check(t, "confirmed", 4)
	if done.Permalink != xReaderPublished || r.frames[1].persisted.Status != "sending" || r.frames[3].persisted.Status != "linking" || r.frames[3].Object["url"] != done.Permalink {
		t.Fatal("published parent and approved source reply were not serialized")
	}
}
