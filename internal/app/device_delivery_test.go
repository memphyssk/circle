package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// No live tab or account. Run with CIRCLE_TEST_PYTHON pointing at a Python
// with Playwright, and optionally CIRCLE_TEST_CHOICE at the Apple model helper.
func TestXApprovalBridge(t *testing.T) {
	py := os.Getenv("CIRCLE_TEST_PYTHON")
	if py == "" {
		t.Skip("requires the isolated Chromium harness")
	}
	for _, scenario := range []string{"double", "remount", "existing", "uncertain", "missing", "package"} {
		t.Run(scenario, func(t *testing.T) {
			r := newXReaderFixture(t)
			r.clock = time.Now()
			w := make(navWire, 32)
			t.Cleanup(func() { r.Disconnected(); r.settled(t, 0) })
			r.SetDevice(func(ctx context.Context, req editor.ChoiceRequest) (string, error) {
				helper := os.Getenv("CIRCLE_TEST_CHOICE")
				if helper == "" {
					return req.Choices[0], nil
				}
				raw, _ := json.Marshal(req)
				model := exec.CommandContext(ctx, helper)
				model.Stdin = bytes.NewReader(raw)
				out, err := model.Output()
				return strings.TrimSpace(string(out)), err
			})
			c := Card{Kind: "comment", Network: "x", Account: xReaderSelf, Profile: xReaderPeer, Name: "Jamie", Target: "Public product release and its cost.",
				Body: "What does that mean for small teams?", URL: xReaderPost, EvidenceID: "target"}
			if scenario == "remount" {
				c.Body = "First  line.\n\nWhat about CPU 🤓?"
			}
			r.st.Real.Items = []Observation{{ID: c.EvidenceID, Text: c.Target, Kind: "post", Profile: c.Profile, Author: c.Name, URL: c.URL, Public: true}}
			if scenario == "missing" || scenario == "package" {
				c = xReviewPost()
			}
			if err := r.st.Real.add(c, r.clock); err != nil {
				t.Fatal(err)
			}
			method := "approve"
			wantURL := xReaderPublished
			if scenario == "uncertain" || scenario == "missing" {
				card := &r.st.Real.Cards[0]
				card.Status, card.Approved = "unknown", r.clock.UnixMilli()
				if scenario == "missing" {
					wantURL = xReaderSelf + "/status/12345"
					card.Status, card.Permalink, card.Result = "partial", wantURL, "Post published. Follow-up held."
				}
				card.ApprovedHash = card.hash()
				card.rememberDelivery()
				if err := r.store.Save(&r.st); err != nil {
					t.Fatal(err)
				}
				next, err := New(r.store, func(string, any) {})
				if err != nil {
					t.Fatal(err)
				}
				next.now = r.now
				next.SetDevice(r.device)
				r.Engine = next
				method = "retryDelivery"
			}
			c = r.st.Real.Cards[0]
			r.Attach(w)
			r.reply(profileHello(fixtureAccount, xReaderSelf))
			w.expect(t, "navigator")
			r.do(t, method, Params{Live: true, ID: c.ID, Rev: c.Rev})
			var attachment Object
			if scenario == "package" {
				attachment = w.expect(t, "attachment")
			}
			cmd := w.expect(t, "execute")
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			proc := exec.CommandContext(ctx, py, "-B", "../../tests/managed_browser/device_delivery.py", scenario, "--verify-route")
			in, _ := proc.StdinPipe()
			out, _ := proc.StdoutPipe()
			proc.Stderr = os.Stderr
			if err := proc.Start(); err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			enc, dec := json.NewEncoder(in), json.NewDecoder(out)
			if attachment != nil {
				if err := enc.Encode(attachment); err != nil {
					t.Fatal(err)
				}
			}
			if err := enc.Encode(cmd); err != nil {
				t.Fatal(err)
			}
			for {
				var packet Object
				if err := dec.Decode(&packet); err != nil {
					t.Fatal(err)
				}
				packet["installation"] = fixtureInstall
				raw, _ := json.Marshal(packet)
				r.Incoming(raw)
				if packet["type"] == "result" {
					t.Log(packet["status"], packet["reason"])
					if scenario == "package" && cmd["kind"] == "post" && packet["status"] == "confirmed" {
						cmd = w.expect(t, "execute")
						if cmd["kind"] != "comment" || cmd["url"] != wantURL || cmd["body"] != c.Comment {
							t.Fatal("broken followup")
						}
						if err := enc.Encode(cmd); err != nil {
							t.Fatal(err)
						}
						continue
					}
					break
				}
				select {
				case msg := <-w:
					if msg["type"] != "publishDecision" {
						t.Fatal(msg["type"])
					}
					t.Log(msg["action"], msg["error"])
					if err := enc.Encode(msg); err != nil {
						t.Fatal(err)
					}
				case <-time.After(24 * time.Second):
					t.Fatal("no decision")
				}
			}
			if err := proc.Wait(); err != nil {
				t.Fatal(err)
			}
			got := r.settled(t, 0).Cards[0]
			if scenario == "package" || scenario == "missing" {
				next, err := New(r.store, func(string, any) {})
				if err != nil {
					t.Fatal(err)
				}
				saved := next.st.Real.Cards[0]
				expected := xReaderPublished
				if scenario == "package" {
					expected = xReaderSelf + "/status/28701"
				}
				if saved.SourceReceipt != expected || saved.Permalink != wantURL || saved.Status != "confirmed" || len(next.st.Real.Cards) != 1 {
					t.Fatal("incomplete persisted package", saved.Status, saved.SourceReceipt)
				}
			}
			if scenario == "existing" {
				if got.Status != "failed" || !strings.Contains(got.Result, "earlier publication") {
					t.Fatal(got.Status, got.Result)
				}
			} else if got.Status != "confirmed" || got.Permalink != wantURL {
				t.Fatal(got.Status, got.Permalink, got.Result)
			}
		})
	}
}
