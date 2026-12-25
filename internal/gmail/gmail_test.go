package gmail

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

const account = "owner@example.test"

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, contentType, data string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data)),
		Header: http.Header{"Content-Type": []string{contentType}}}
}
func okJSON(s string) *http.Response { return response(200, "application/json", s) }

const identityJSON = `{"email":"owner@example.test","email_verified":true,"sub":"42"}`
const inbound = `{"id":"in1","threadId":"t","subject":"Project","sender":"maya@example.test","addressDisplayNames":[{"emailAddress":"maya@example.test","displayName":"Maya"}],"date":"2026-12-01T10:00:00Z","plaintextBody":"How is it going?","toRecipients":["owner@example.test"],"labelIds":["INBOX"]}`
const direct = `{"id":"t","viewUrl":"https://mail.google.com/mail/u/0/#inbox/t","messageCount":1,"messages":[` + inbound + `]}`
const answered = `{"id":"t","messageCount":2,"messages":[` + inbound + `,{"id":"out","threadId":"t","sender":"alias@example.test","labelIds":["SENT"]}]}`
const challenge = `{"resultType":"input_required","requestState":"opaque","inputRequests":{"approval_choice":{"method":"elicitation/create","params":{"mode":"form","message":"To Maya","requestedSchema":{"properties":{"approval_choice":{"title":"Confirm Google operation?","enum":["ALLOW_ONCE","ALLOW_TOOL_ALWAYS","DENY_ONCE"]}}}}}}}`
const accepted = `{"id":"out1","threadId":"t"}`

func complete(data string) string {
	return `{"resultType":"complete","structuredContent":` + data + `}`
}

type toolCall struct {
	Name, RequestState string
	Arguments          object
	InputResponses     object
	Meta               object `json:"_meta"`
}
type fixture struct {
	t                  *testing.T
	identity, rotation string
	tools              []toolCall
	result             func(toolCall) string
}

func (f *fixture) config() Config {
	return Config{ClientID: "example", ClientSecret: "private-client", RefreshToken: "private-refresh", Subject: "42", CanSend: true,
		transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() == tokenURL {
				if r.ParseForm() != nil || r.PostForm.Get("refresh_token") != "private-refresh" {
					f.t.Fatal("wrong refresh request")
				}
				return okJSON(`{"access_token":"private-access","refresh_token":"` + f.rotation + `"}`), nil
			}
			if r.Header.Get("Authorization") != "Bearer private-access" || r.URL.RawQuery != "" {
				f.t.Fatal("authorization failed")
			}
			switch r.URL.String() {
			case infoURL:
				if f.identity != "" {
					return okJSON(f.identity), nil
				}
				return okJSON(identityJSON), nil
			case gmailURL:
				var req struct {
					ID     int
					Method string
					Params toolCall
				}
				if r.Method != "POST" || r.Header.Get("MCP-Protocol-Version") != protocol ||
					json.NewDecoder(r.Body).Decode(&req) != nil || req.Method != "tools/call" || req.Params.Meta["io.modelcontextprotocol/clientCapabilities"] == nil {
					f.t.Fatal("incorrect Workspace protocol")
				}
				f.tools = append(f.tools, req.Params)
				if f.result == nil {
					f.t.Fatal("unexpected tool operation")
				}
				data := f.result(req.Params)
				if data == "lost" {
					return nil, errors.New("sensitive provider failure private-access")
				}
				b, err := json.Marshal(object{"jsonrpc": "2.0", "id": req.ID, "result": json.RawMessage(data)})
				if err != nil {
					f.t.Fatal(err)
				}
				if req.Params.Name == "get_thread" {
					return response(200, "text/event-stream; charset=utf-8", ": heartbeat\n\ndata: "+string(b)+"\n\n"), nil
				}
				return okJSON(string(b)), nil
			default:
				f.t.Fatal("unexpected HTTP destination")
			}
			return nil, errors.New("unexpected request")
		})}
}
func TestDesktopOAuthLocalCallback(t *testing.T) {
	for _, send := range []bool{false, true} {
		var auth url.Values
		c := Config{ClientID: "client", ClientSecret: "secret", transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case tokenURL:
				if r.ParseForm() != nil {
					t.Fatal("invalid exchange")
				}
				digest := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
				if auth.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(digest[:]) ||
					r.PostForm.Get("code") != "valid" || r.PostForm.Get("redirect_uri") != auth.Get("redirect_uri") {
					t.Fatal("PKCE or callback mismatch")
				}
				return okJSON(`{"access_token":"access","refresh_token":"refresh","scope":"` + auth.Get("scope") + `"}`), nil
			case infoURL:
				return okJSON(identityJSON), nil
			}
			t.Fatal("unexpected destination")
			return nil, nil
		})}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		cfg, owner, err := c.Connect(ctx, send, func(s string) error {
			u, e := url.Parse(s)
			if e != nil || !strings.HasPrefix(s, authURL+"?") {
				t.Fatal("unexpected browser URL")
			}
			auth = u.Query()
			if strings.Contains(s, "secret") || auth.Get("state") == "" || auth.Get("code_challenge_method") != "S256" ||
				!strings.Contains(auth.Get("scope"), readScope) || strings.Contains(auth.Get("scope"), sendScope) != send {
				t.Fatal("incorrect consent options")
			}
			redirect := auth.Get("redirect_uri")
			if !strings.HasPrefix(redirect, "http://127.0.0.1:") {
				t.Fatal("not a loopback callback")
			}
			for _, step := range []struct {
				state  string
				status int
			}{{"wrong", 400}, {auth.Get("state"), 200}} {
				req, e := http.NewRequestWithContext(ctx, "GET", redirect+"?code=valid&state="+step.state, nil)
				if e != nil {
					return e
				}
				resp, e := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Do(req)
				if e != nil {
					return e
				}
				resp.Body.Close()
				if resp.StatusCode != step.status {
					t.Fatal("incorrect callback state handling")
				}
			}
			return nil
		})
		cancel()
		if err != nil || owner != account || cfg.Subject != "42" || cfg.RefreshToken != "refresh" || cfg.CanSend != send {
			t.Fatalf("sign-in failed, %v", err)
		}
	}
}

func TestSearchFetchesThreadsDeduplicatesAndReportsOmissions(t *testing.T) {
	f := fixture{t: t, result: func(call toolCall) string {
		switch call.Name {
		case "search_threads":
			if call.Arguments["query"] != "newer_than:2d" || call.Arguments["view"] != "THREAD_VIEW_IDS_ONLY" {
				t.Fatal("wrong query")
			}
			if call.Arguments["pageToken"] == "page2" {
				return complete(`{"threads":[{"id":"t"},{"id":"incomplete"}],"nextPageToken":"page3"}`)
			}
			return complete(`{"threads":[{"id":"t"}],"nextPageToken":"page2","omittedContent":{"omittedReasonCounts":[{"reason":"ENCRYPTED","omittedCount":2}]}}`)
		case "get_thread":
			if call.Arguments["threadId"] == "incomplete" {
				return complete(`{"id":"incomplete","messageCount":1}`)
			}
			return complete(direct)
		}
		t.Fatal("unexpected write")
		return ""
	}}
	result, err := f.config().Search(context.Background(), account, "newer_than:2d", 2)
	if err != nil || len(result.Messages) != 1 || result.Omitted != 3 || !result.More || len(f.tools) != 4 {
		t.Fatalf("incorrect coverage %v %v", result, err)
	}
	m := result.Messages[0]
	if m.Account != account || !m.CanReply || m.From != "maya@example.test" || m.Body != "How is it going?" || m.Name != "Maya" || m.URL == "" || m.Date.IsZero() {
		t.Fatal("missing message fields")
	}
}

func card() Message {
	return Message{ID: "in1", ThreadID: "t", Subject: "Project", Account: account, From: "maya@example.test", CanReply: true}
}

func TestRecipientAndThreadChecks(t *testing.T) {
	for name, invalid := range map[string]string{
		"manual reply": answered,
		"new arrival":  strings.Replace(direct, "in1", "in2", 1),
		"subject":      strings.Replace(direct, "Project", "Different", 1),
		"other sender": strings.Replace(direct, "maya@", "someone@", 1),
		"group":        strings.Replace(direct, "[\"owner@example.test\"]", "[\"owner@example.test\",\"other@example.test\"]", 1),
		"wrong thread": strings.Replace(direct, `"id":"t"`, `"id":"other"`, 1),
		"incomplete":   strings.Replace(direct, `"messageCount":1`, `"messageCount":2`, 1),
		"empty":        `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := fixture{t: t, result: func(c toolCall) string {
				if c.Name != "get_thread" {
					t.Fatal("write should not be attempted")
				}
				return complete(invalid)
			}}
			if _, err := f.config().Send(context.Background(), card(), "Approved"); err != ErrStale {
				t.Fatalf("want stale, got %v", err)
			}
		})
	}
}

func TestApprovalBindsExactReply(t *testing.T) {
	var writes, reads, prompts int
	var first object
	f := fixture{t: t, result: func(c toolCall) string {
		if c.Name == "get_thread" {
			reads++
			return complete(direct)
		}
		writes++
		if c.Name != "reply" || c.Arguments["body"] != "Approved" || c.Arguments["messageId"] != "in1" ||
			c.Arguments["replyAll"] != false || c.Arguments["includeSignature"] != false ||
			!reflect.DeepEqual(c.Arguments["to"], []any{"maya@example.test"}) ||
			!reflect.DeepEqual(c.Arguments["cc"], []any{}) || !reflect.DeepEqual(c.Arguments["bcc"], []any{}) {
			t.Fatal("reply changed")
		}
		if writes == 1 {
			first = c.Arguments
			return challenge
		}
		if c.RequestState != "opaque" || !reflect.DeepEqual(first, c.Arguments) ||
			!reflect.DeepEqual(c.InputResponses, object{"approval_choice": object{"action": "accept", "content": object{"approval_choice": "ALLOW_ONCE"}}}) {
			t.Fatal("approval binding lost")
		}
		return complete(accepted)
	}}
	ctx := WithConfirm(context.Background(), func(s string) bool {
		prompts++
		return strings.Contains(s, "To Maya") && !strings.Contains(s, "opaque")
	})
	got, err := f.config().Send(ctx, card(), "Approved")
	if err != nil || got != "out1" || writes != 2 || reads != 2 || prompts != 1 {
		t.Fatalf("wrong result %v %v", got, err)
	}
}

func TestStopAfterDeclineOrUncertainOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		confirm     func(string) bool
		want        error
	}{
		{"unattended", challenge, nil, ErrConfirmation},
		{"declined", challenge, func(string) bool { return false }, ErrDenied},
		{"changed while approving", challenge, func(string) bool { return true }, ErrStale},
		{"lost outcome", "lost", nil, ErrUnknown},
		{"mismatched receipt", complete(`{"id":"out","threadId":"other"}`), nil, ErrUnknown},
		{"blocked", `{"isError":true,"_meta":{"google.com/error":{"details":[{"reason":"AdminPolicyBlock"}]}}}`, nil, ErrBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			f := fixture{t: t, result: func(c toolCall) string {
				if c.Name == "get_thread" {
					if writes > 0 {
						return complete(answered)
					}
					return complete(direct)
				}
				writes++
				return tc.reply
			}}
			ctx := WithConfirm(context.Background(), tc.confirm)
			if id, err := f.config().Send(ctx, card(), "Approved"); id != "" || err != tc.want || writes != 1 {
				t.Fatalf("wrong failure handling %v writes %d", err, writes)
			}
		})
	}
}

func TestIdentityScopeAndRotation(t *testing.T) {
	f := fixture{t: t}
	c := f.config()
	ctx := context.Background()
	c.CanSend = false
	if _, err := c.Send(ctx, card(), "Approved"); err != ErrReconnect {
		t.Fatalf("missing send grant %v", err)
	}
	c.CanSend = true
	f.identity = strings.Replace(identityJSON, "42", "43", 1)
	if _, err := c.Send(ctx, card(), "Approved"); err != ErrStale {
		t.Fatalf("different subject %v", err)
	}
	f.identity = ""
	f.rotation = "rotated"
	if _, err := c.Search(ctx, account, "in:inbox", 1); err != ErrReconnect {
		t.Fatalf("unstored token %v", err)
	}
	f.result = func(toolCall) string { return `{"content":[{"type":"text","text":"{}"}]}` }
	var saved Config
	ctx = WithTokenUpdate(ctx, func(v Config) error { saved = v; return nil })
	if _, err := c.Search(ctx, account, "in:inbox", 1); err != nil || saved.RefreshToken != "rotated" {
		t.Fatalf("rotation failed %v", err)
	}
}

func TestPauseDuringConfirmationBlocksWrite(t *testing.T) {
	active := true
	writes := 0
	f := fixture{t: t, result: func(c toolCall) string {
		if c.Name == "get_thread" {
			return complete(direct)
		}
		writes++
		return challenge
	}}
	ctx := WithSendGuard(context.Background(), func() bool { return active })
	ctx = WithConfirm(ctx, func(string) bool { active = false; return true })
	if _, err := f.config().Send(ctx, card(), "Approved"); err != ErrStale || writes != 1 {
		t.Fatalf("paused action proceeded %v", err)
	}
}

func TestNoCredentialLeakOrCrossHostRedirect(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		c := Config{ClientID: "example", Subject: "42", RefreshToken: "private-refresh", transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != tokenURL {
				t.Fatal("followed redirect")
			}
			if redirect {
				resp := response(307, "text/plain", "private-refresh")
				resp.Header.Set("Location", "https://example.test/never")
				return resp, nil
			}
			return nil, errors.New("private-refresh")
		})}
		if _, err := c.Search(context.Background(), account, "in:inbox", 3); err == nil || strings.Contains(err.Error(), "private-refresh") {
			t.Fatal("leaked credential")
		}
	}
}
