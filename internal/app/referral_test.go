package app

import (
	"context"
	"encoding/json"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralStagedAndRemove")
}

func TestReferralRejectsInvalidEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralRejectsInvalidEvidence")
}

func TestReferralFailureAndEvidenceRace(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReferralFailureAndEvidenceRace")
}
