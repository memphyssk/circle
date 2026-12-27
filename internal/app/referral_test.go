package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

const (
	refLI    = li + "in/ada-lee/"
	refX     = xBase + "ada_db"
	refPost  = li + "feed/update/urn:li:activity:9876543210/"
	refText  = "I measured write loss on promotion during replica lag."
	refPlain = "Compare the commit positions before promoting the replica."
	refBody  = "I'd compare the commit positions first. [person] traced the same gap to a lagging replica."
	refWhy   = "The write loss during promotion matches their public account of replication lag."
)

func addReferralExample(b *Board, now time.Time, x bool) {
	p := Person{ID: "contact-ada", Name: "Ada Lee", Profile: refLI, XProfile: refX, Star: true, Note: "private salary", Email: "personal@example.com"}
	o := Observation{ID: "example", Kind: "post", Author: p.Name, Profile: refLI, URL: refPost, Text: refText, Public: true, Date: now.Add(-time.Hour).Format(time.RFC3339)}
	if x {
		o.Profile, o.URL = refX, refX+"/status/10101"
	}
	b.People = append(b.People, p)
	b.Items = append(b.Items, o)
}

type recommendFixture struct {
	adjustmentWriter
	answer       editor.Recommendation
	recommendErr error
	during       func()
	received     []editor.PublicVoice
	input        editor.Brief
}

func (w *recommendFixture) Recommend(_ context.Context, b editor.Brief, p []editor.PublicVoice) (editor.Recommendation, error) {
	w.received, w.input = p, b
	if w.during != nil {
		w.during()
	}
	return w.answer, w.recommendErr
}
func testRecommender() *recommendFixture {
	return &recommendFixture{adjustmentWriter: adjustmentWriter{draft: editor.Draft{Body: refPlain}}, answer: editor.Recommendation{Choice: 1, Body: refBody, Why: refWhy}}
}

// Run real feed draft and recommendation decoding against a fixture transport,
// then deliver the approved package to the fake browser and inspect the receipt.
func TestReferralFeedThroughApproval(t *testing.T) {
	for _, net := range []string{"linkedin", "x"} {
		t.Run(net, func(t *testing.T) {
			x := net == "x"
			r := newXReaderFixture(t)
			r.st.Settings.AIKey = "fixture"
			r.st.Real.Research.Off = true
			o := readerPeerItem("post", r.clock)
			o.Text = "We still lose a few writes every time we promote a replica."
			name, profile := "ada_db", refX
			if !x {
				o.URL, o.Profile = fixturePost, member
				name, profile = "Ada Lee", refLI
				r.transform = func(cmd Object, resp *Reply) { resp.URL, resp.Receipt = fixturePost, postedReply }
			}
			r.st.Real.Items = []Observation{o}
			addReferralExample(&r.st.Real, r.clock, x)
			before := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = before })
			calls := 0
			http.DefaultTransport = editorialTransport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				raw, _ := io.ReadAll(req.Body)
				in := string(raw)
				var result string
				switch {
				case strings.Contains(in, "investigation_plan"):
					result = `{"links":[],"urls":[],"queries":[]}`
				case strings.Contains(in, "editorial_draft"):
					result = `{"body":"` + refPlain + `","title":"","punchline":"","imagePrompt":"","alt":"","reason":"The author needs a practical comparison."}`
				case strings.Contains(in, "public_recommendation"):
					calls++
					if !strings.Contains(in, refText) || !strings.Contains(in, refPlain) || strings.Contains(in, "private salary") || strings.Contains(in, "personal@example") {
						t.Fatal("wrong recommendation context")
					}
					result = `{"choice":1,"body":"` + refBody + `","why":"` + refWhy + `"}`
				default:
					t.Fatal("unexpected request")
				}
				envelope, _ := json.Marshal(Object{"status": "completed", "output": []Object{{"type": "message", "content": []Object{{"type": "output_text", "text": result}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(envelope)))}, nil
			})
			if err := r.write(context.Background(), "suggest", Params{Live: true, ID: o.ID, Network: net}); err != nil {
				t.Fatal(err)
			}
			c := r.settled(t, 0).Cards[0]
			if calls != 1 || c.Status != "review" || c.Slot != 1 || c.ApprovedHash != "" || c.Referral == nil || c.Referral.Profile != profile || c.Referral.Why != refWhy || !exactMention(c.Body, name) || c.Referral.BaseBody != refPlain || c.Profile != o.Profile || c.URL != o.URL || r.st.Real.People[0].LastTag != 0 {
				t.Fatalf("unexpected review package: %#v", c)
			}
			r.do(t, "approve", Params{Live: true, ID: c.ID, Rev: c.Rev})
			result := r.check(t, "confirmed", 1)
			cmd := r.frames[0].Object
			tag, ok := cmd["referral"].(Object)
			raw, _ := json.Marshal(cmd)
			if !ok || tag["name"] != name || tag["profile"] != profile || len(tag) != 2 || cmd["profile"] != o.Profile || cmd["url"] != o.URL || cmd["body"] != c.Body ||
				strings.Contains(string(raw), refWhy) || strings.Contains(string(raw), refText) || strings.Contains(string(raw), refPlain) || result.ApprovedHash != result.hash() ||
				r.st.Real.People[0].LastTag != r.clock.UnixMilli() {
				t.Fatal("missing confirmation or incorrect browser package", cmd)
			}
		})
	}
}

func TestReferralStagedAndRemove(t *testing.T) {
	skipLegacyContract(t)
	for _, x := range []bool{false, true} {
		r := stagedReplyRig(t)
		addReferralExample(&r.st.Real, r.clock, x)
		w := testRecommender()
		if x {
			w.err = editor.ErrNoContribution
			w.answer.Plain = refPlain
		}
		if err := r.personalizeNetworks(context.Background(), r.clock, r.st.Settings, w, !x, x); err != nil {
			t.Fatal(err)
		}
		if len(r.st.Real.Cards) != 1 || len(w.received) != 1 || w.received[0].Evidence != refText {
			t.Fatal(r.st.Real.Cards, w.received)
		}
		c := r.st.Real.Cards[0]
		if c.Referral == nil || c.Referral.BaseBody != refPlain || c.Status != "review" || c.Slot != 1 || !x && (c.Kind != "reply" || c.URL != originalComment) || x && c.URL != xReaderPost {
			t.Fatal("lost destination or fallback", c)
		}
		key := Params{Live: true, ID: c.ID, Rev: c.Rev}
		r.do(t, "removeReferral", key)
		r.reject(t, "approve", key)
		r.reject(t, "removeReferral", key)
		next := r.st.Real.Cards[0]
		if next.Body != refPlain || next.Referral != nil || next.Rev != 2 || next.Slot != c.Slot || next.Status != "review" || next.ApprovedHash != "" || next.validate() != nil {
			t.Fatal(next)
		}
	}
}

func TestReferralRejectsInvalidEvidence(t *testing.T) {
	skipLegacyContract(t)
	for label, edit := range map[string]func(*Board, time.Time){
		"muted":          func(b *Board, _ time.Time) { b.People[0].Muted = true },
		"alias":          func(b *Board, _ time.Time) { b.People = append(b.People, b.People[0]) },
		"unconnected":    func(b *Board, _ time.Time) { b.People[0].Star = false; b.People[0].Email = "" },
		"private":        func(b *Board, _ time.Time) { b.Items[1].Public = false },
		"target-private": func(b *Board, _ time.Time) { b.Items[0].Public = false },
		"author":         func(b *Board, _ time.Time) { b.People[0].Profile = member; b.Items[1].Profile = member },
		"self":           func(b *Board, _ time.Time) { b.People[0].Profile = fixtureAccount; b.Items[1].Profile = fixtureAccount },
		"renamed":        func(b *Board, _ time.Time) { b.Items[1].Author = "Another Ada" },
		"stale":          func(b *Board, now time.Time) { b.Items[1].Date = now.Add(-topicWindow).Format(time.RFC3339) },
		"reacted":        func(b *Board, _ time.Time) { b.Items[1].Kind = "reaction" },
		"quoted":         func(b *Board, _ time.Time) { b.Items[1].Text = "“I wrote the analysis.”" },
		"current thread": func(b *Board, _ time.Time) { b.Items[1].Kind, b.Items[1].URL = "comment", originalComment },
		"old visibility": func(b *Board, _ time.Time) { o := b.Items[1]; o.Public = false; b.Items = append(b.Items, o) },
		"cooldown":       func(b *Board, now time.Time) { b.People[0].LastTag = now.Add(-tagInterval).UnixMilli() + 1 },
		"reserved post":  func(b *Board, _ time.Time) { b.Cards = []Card{{Status: "approved", MentionURL: refLI}} },
		"reserved other network": func(b *Board, _ time.Time) {
			b.Cards = []Card{{Status: "retrying", Referral: &Referral{Profile: refX}}}
		},
	} {
		t.Run(label, func(t *testing.T) {
			now := time.Now()
			o := Observation{ID: "ask", Kind: "post", Profile: member, Author: "Jamie", URL: fixturePost, Public: true, Text: "Looking for someone to help trace replica lag."}
			b := Board{Items: []Observation{o}}
			addReferralExample(&b, now, false)
			c := Card{Kind: "comment", Profile: member, Account: fixtureAccount, Name: o.Author, URL: o.URL, Target: o.Text, EvidenceID: o.ID}
			if len(b.referralMatches(c, now, nil)) != 1 {
				t.Fatal("fixture not eligible")
			}
			edit(&b, now)
			if rows := b.referralMatches(c, now, nil); len(rows) != 0 {
				t.Fatal(rows)
			}
		})
	}
}

func TestReferralFailureAndEvidenceRace(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"pass", "error", "bad choice", "extra handle", "changed during generation", "changed after approval", "muted", "adjust", "remove via adjust"} {
		t.Run(mode, func(t *testing.T) {
			r := stagedReplyRig(t)
			addReferralExample(&r.st.Real, r.clock, true)
			w := testRecommender()
			switch mode {
			case "pass":
				w.answer = editor.Recommendation{}
			case "error":
				w.recommendErr = errors.New("unavailable")
			case "bad choice":
				w.answer.Choice = 3
			case "extra handle":
				w.answer.Body += " @other"
			case "changed during generation":
				w.during = func() { r.st.Real.People[len(r.st.Real.People)-1].Muted = true }
			}
			if err := r.personalizeNetworks(context.Background(), r.clock, r.st.Settings, w, false, true); err != nil {
				t.Fatal(err)
			}
			b := &r.st.Real
			if len(b.Cards) != 1 {
				t.Fatal("lost ordinary draft")
			}
			c := &b.Cards[0]
			switch mode {
			case "changed after approval", "muted":
				if c.Referral == nil {
					t.Fatal("no referral")
				}
				c.Status, c.ApprovedHash = "approved", c.hash()
				if mode == "muted" {
					if err := b.invalidateContact(b.People[len(b.People)-1], r.clock); err != nil {
						t.Fatal(err)
					}
				} else {
					b.Items[len(b.Items)-1].Text += " Correction."
					if b.guardPackage(*c, r.clock) == nil {
						t.Fatal("stale authorization")
					}
					b.staleSources(r.clock)
				}
				if c.ApprovedHash != "" || c.Rev != 2 || c.Status != "review" {
					t.Fatal("not returned to review", c)
				}
			case "adjust", "remove via adjust":
				p := Params{ID: c.ID, Rev: c.Rev, Live: true, Feedback: "remove the tag"}
				if mode == "adjust" {
					p.Feedback = "make it shorter"
					w.draft.Body = "Compare the last durable commit first."
					w.answer.Body = "Check durable commits first. [person] measured this lag."
				}
				if err := r.revise(context.Background(), p, w); err != nil {
					t.Fatal(err)
				}
				c = &r.st.Real.Cards[0]
				if c.Status != "review" || c.Rev != 2 || c.ApprovedHash != "" {
					t.Fatal(c)
				}
				if mode == "adjust" {
					if c.Referral == nil || c.Referral.BaseBody != w.draft.Body || !exactMention(c.Body, "ada_db") || w.input.Feedback != p.Feedback {
						t.Fatal(c)
					}
					return
				}
			}
			if c.Referral != nil || c.Body != refPlain {
				t.Fatal(c)
			}
		})
	}
}
