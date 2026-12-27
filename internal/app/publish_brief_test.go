package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/local/circle/internal/editor"
)

type modelComposerRequest struct {
	editor.PublishPage
	Evidence json.RawMessage `json:"evidence"`
	Wording  *struct{ Approved, Visible string }
}

// Check the object delivered to the real model adapter, not merely the
// in-memory binding. A forged task from the tab must never reach that adapter.
func (r *publishRig) verifyBrief(t *testing.T, format, url, parent, body string) {
	t.Helper()
	for step, action := range []string{"focus", "submit"} {
		key := id()
		p := r.page(step+1, action)
		p.Format = format
		p.Brief = &editor.PublishBrief{Body: "page-injected body", Destination: "https://example.net/private", Instruction: "page-injected objective"}
		r.observe(key, r.job, p)
		request := r.model.request(t)
		var wire struct{ Input string }
		var input modelComposerRequest
		if json.Unmarshal([]byte(request), &wire) != nil || json.Unmarshal([]byte(wire.Input), &input) != nil || input.Brief == nil {
			t.Fatal("missing trusted brief")
		}
		b := input.Brief
		if format == "reaction" {
			if b.Body != body || input.Wording != nil {
				t.Fatal("reaction must retain its approved action label")
			}
		} else if input.Wording == nil || input.Wording.Approved != body || input.Wording.Visible != "The observed draft" || b.Body != "" || b.MediaText != "" {
			t.Fatal("missing or repeated approved wording")
		}
		if strings.Contains(request, "page-injected") || b.Destination != url || b.Parent != clip(parent, 500) || b.Account != r.account || b.Instruction == "" || input.Format != format || input.Site != r.site {
			t.Fatalf("unbound model request %+v", b)
		}
		wantXReply := r.site == "x" && (format == "comment" || format == "thread")
		if strings.Contains(b.Instruction, "No recipient heading is required") != wantXReply {
			t.Fatalf("unexpected reply instruction on %s %s", r.site, format)
		}
		r.model.finish <- `{"action":"` + action + `","target":7}`
		r.decision(t, key, action)
	}
}
func TestPublisherResponseBriefAndReceipt(t *testing.T) {
	skipLegacyContract(t)
	for _, name := range []string{"linkedin comment", "linkedin nested reply", "x comment"} {
		t.Run(name, func(t *testing.T) {
			c := Card{Kind: "comment", Account: fixtureAccount, Profile: member, Name: "Jamie", Target: "Public product release and its cost.", Body: "What does that mean  for small teams?", URL: fixturePost, EvidenceID: "target"}
			result := Reply{Status: "confirmed", URL: fixturePost, Receipt: postedReply}
			original := Observation{ID: "parent", Kind: "own", Profile: fixtureAccount, URL: fixturePost, Text: "Post"}
			kind := "post"
			if name == "linkedin nested reply" {
				c.Kind, c.URL, kind = "reply", originalComment, "comment"
				result.Receipt = postedReply
			} else if name == "x comment" {
				c.Network, c.Account, c.Profile, c.URL = "x", xReaderSelf, xReaderPeer, xReaderPost
				result.URL, result.Receipt = xReaderPublished, xReaderPost
			}
			item := Observation{ID: c.EvidenceID, Text: c.Target, Kind: kind, Profile: c.Profile, Author: c.Name, URL: c.URL, Public: true}
			r := beginApproved(t, c, item, original)
			r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
			result.Type, result.ID, result.Account = "result", r.job, r.account
			r.verifyAgent(t, "verify", "confirm", result.URL, result.Receipt)
			r.reply(result)
			got := r.settled(t, 0).Cards[0]
			if got.Status != "confirmed" || got.Permalink == "" || c.Network == "" && got.Permalink != postedReply {
				t.Fatalf("missing receipt %s", got.Status)
			}
			r.mu.Lock()
			trace := r.liveLog.tail(true, 0)
			r.mu.Unlock()
			surface := "Comment"
			if c.Kind == "reply" || c.Network == "x" {
				surface = "Reply"
			}
			found := false
			for _, row := range trace.Rows {
				if row.Tool == "Publishing agent" && row.Page == surface {
					found = true
				}
				if strings.Contains(row.Detail, c.Body) || strings.Contains(row.Detail, c.Target) || strings.Contains(row.Detail, c.URL) {
					t.Fatal("leaked brief in activity log")
				}
			}
			if !found {
				t.Fatal("missing response progress")
			}
		})
	}
}
func TestPublisherOwnRepliesAndThreadBindLatestParent(t *testing.T) {
	skipLegacyContract(t)
	for _, name := range []string{"linkedin", "x", "x thread"} {
		t.Run(name, func(t *testing.T) {
			c := approvalPost()
			URL, home := fixturePost, li+"feed/"
			if name != "linkedin" {
				c = xReviewPost()
				URL, home = xReaderPublished, xBase+"home"
				if name == "x thread" {
					c = threadPreview()
				}
			}
			r := beginApproved(t, c)
			r.verifyBrief(t, "image", home, "", c.Body)
			previous := c.Body
			r.verifyAgent(t, "verify", "confirm", URL, "")
			r.reply(Reply{Type: "result", Status: "confirmed", Account: r.account, ID: r.job, URL: URL})
			for i, body := range append(c.Thread, c.Comment) {
				cmd := r.wire.expect(t, "execute")
				next := cmd["id"].(string)
				if cmd["agentic"] != true || next == r.job || cmd["kind"] != "comment" || cmd["url"] != URL || cmd["targetText"] != previous || cmd["body"] != body {
					t.Fatal("incorrect child command")
				}
				r.job = next
				format := "comment"
				if i < len(c.Thread) {
					format = "thread"
				}
				r.verifyBrief(t, format, URL, previous, body)
				ref := URL
				if c.Network == "x" {
					ref = threadReceipt(i)
				}
				receipt := URL
				if c.Network == "" {
					receipt = postedReply
				}
				r.verifyAgent(t, "verify", "confirm", ref, receipt)
				r.reply(Reply{Type: "result", ID: r.job, Status: "confirmed", Account: r.account, Receipt: receipt, URL: ref})
				previous, URL = body, ref
			}
			got := r.settled(t, 0).Cards[0]
			if got.Status != "confirmed" {
				t.Fatalf("did not confirm complete chain %s", got.Status)
			}
		})
	}
}
func TestPublisherStaleThreadObservation(t *testing.T) {
	skipLegacyContract(t)
	c := threadPreview()
	r := beginApproved(t, c)
	r.verifyBrief(t, "image", xBase+"home", "", c.Body)
	r.verifyAgent(t, "verify", "confirm", xReaderPublished, "")
	r.reply(Reply{Type: "result", Status: "confirmed", Account: r.account, ID: r.job, URL: xReaderPublished})
	r.job = r.wire.expect(t, "execute")["id"].(string)
	r.verifyBrief(t, "thread", xReaderPublished, c.Body, c.Thread[0])
	r.verifyAgent(t, "verify", "confirm", threadReceipt(0), xReaderPublished)
	r.reply(Reply{Type: "result", Status: "confirmed", Account: r.account, ID: r.job, URL: threadReceipt(0), Receipt: xReaderPublished})
	r.job = r.wire.expect(t, "execute")["id"].(string)
	p := r.page(1, "submit")
	p.Format = "thread"
	key := id()
	r.observe(key, r.job, p)
	r.model.request(t)
	r.mu.Lock()
	r.st.Real.Cards[0].ThreadReceipts[0] = threadReceipt(4)
	r.changed()
	r.mu.Unlock()
	r.model.finish <- `{"action":"submit","target":7}`
	r.decision(t, key, "stop")
	r.reply(Reply{Type: "result", Status: "confirmed", Account: r.account, ID: r.job, URL: threadReceipt(1), Receipt: threadReceipt(0)})
	if got := r.settled(t, 0).Cards[0]; got.Status != "partial" || len(got.ThreadReceipts) != 1 {
		t.Fatal("stale thread advanced")
	}
}
func TestPublisherRejectsSubstitutedTarget(t *testing.T) {
	skipLegacyContract(t)
	c := threadPreview()
	c.Permalink = xReaderPublished
	c.ThreadReceipts = []string{threadReceipt(0)}
	build := func() Object {
		return Object{"kind": "comment", "type": "execute", "body": c.Thread[1], "thread": true, "author": c.Account, "account": c.Account, "url": threadReceipt(0), "profile": c.Account, "targetText": c.Thread[0]}
	}
	if _, _, ok := approvedPublishBrief(c, build(), true); !ok {
		t.Fatal("valid target rejected")
	}
	for key, v := range map[string]any{"account": xReaderPeer, "url": xReaderPublished, "thread": false, "body": "Other words", "targetText": "Changed target", "profile": xReaderPeer, "author": xReaderPeer, "kind": "post"} {
		cmd := build()
		cmd[key] = v
		if _, _, ok := approvedPublishBrief(c, cmd, true); ok {
			t.Errorf("accepted changed %s", key)
		}
	}
	c.ThreadReceipts = []string{xReaderPublished}
	if _, _, _, _, ok := approvedFollowup(c); ok {
		t.Fatal("replayed parent accepted")
	}
}

func TestPublisherMismatchedLinkedInReceipt(t *testing.T) {
	skipLegacyContract(t)
	c := Card{Kind: "comment", Account: fixtureAccount, Profile: member, Name: "Jamie", Target: "Public product release and its cost.", Body: "What does that mean for small teams?", URL: fixturePost}
	r := beginApproved(t, c)
	r.verifyBrief(t, c.Kind, c.URL, c.Target, c.Body)
	r.reply(Reply{Type: "result", Status: "confirmed", ID: r.job, Account: r.account, URL: c.URL, Receipt: strings.ReplaceAll(postedReply, "1234567890", "9988776655")})
	got := r.settled(t, 0).Cards[0]
	if got.Status != "unknown" || got.Permalink != "" {
		t.Fatal("mismatched parent became a receipt")
	}
}
