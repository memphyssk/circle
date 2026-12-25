package gmail

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	newTo      = "Maya+project@example.test"
	newSubject = "Café planning — 東京"
	newBody    = "Maya,\n\nAre you free on Friday? ☕️\n\nAlex"
)

func TestValidateNewSingleMailbox(t *testing.T) {
	for _, v := range []string{"", account, "OWNER@EXAMPLE.TEST", "owner+news@example.test",
		"maya", "@example.org", "Maya <maya@example.org>", "<maya@example.org>", "maya@example.org (Maya)",
		"maya@example.org,pat@example.org", "maya@example.org;pat@example.org", "Team: maya@example.org;",
		"maya@example.org\r\nBcc: eve@example.org", "maya@example.org\n", "maya@exam\x00ple.org",
		" maya@example.org", "maya@example.org ", "mailto:maya@example.org", "maya@localhost",
		"maya@-example.org", "maya@exa_mple.org", "ma..ya@example.org", "maya@@example.org",
		"maya\u202e@example.org", "ma\xffya@example.org", strings.Repeat("x", 65) + "@example.org"} {
		if ValidateNew(account, v, newSubject, newBody) == nil {
			t.Errorf("accepted %q", v)
		}
	}
	for _, v := range []string{"alexsmith@gmail.com", "A.lex.Smith+other@gmail.com", "alex.smith@GoogleMail.com"} {
		if ValidateNew("alex.smith@gmail.com", v, newSubject, newBody) == nil {
			t.Errorf("accepted Gmail self alias %q", v)
		}
	}
	for _, v := range []string{newTo, "o.wner@example.test", "josé@example.test", "élève@exemple.fr", "阿明@例子.测试", "o'connor@example.test"} {
		if err := ValidateNew(account, v, newSubject, newBody); err != nil {
			t.Errorf("rejected %q: %v", v, err)
		}
	}
}

func TestValidateNewPlainTextLimits(t *testing.T) {
	for _, v := range []string{"", "   ", "\n", "\u200b", "h\u202ei", "  Hello", "Subject\nCc: hidden@example.test", "Subject\rBcc: hidden@example.test",
		"Subject\u2028Bcc", "line\u2029break", "tab\tstop", "null\x00", "bad\xff", strings.Repeat("é", 241)} {
		if ValidateNew(account, newTo, v, newBody) == nil {
			t.Errorf("accepted invalid subject %q", v)
		}
	}
	for _, v := range []string{"", "   \n\t", "\ufeff", "\u202eTesting", "hi\x00", "\xff", "\x1b", "\u0085", strings.Repeat("日", 3001)} {
		if ValidateNew(account, newTo, newSubject, v) == nil {
			t.Error("accepted invalid body")
		}
	}
	if err := ValidateNew(account, newTo, strings.Repeat("日", 240), strings.Repeat("☕", 3000)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNew("Alex <owner@example.test>", newTo, newSubject, newBody); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

func TestSendNewExactApprovedFields(t *testing.T) {
	var guards, prompts, writes int
	f := fixture{t: t, result: func(c toolCall) string {
		writes++
		expected := object{"to": []any{newTo}, "cc": []any{}, "bcc": []any{}, "subject": newSubject,
			"body": newBody, "includeSignature": false}
		if c.Name != "send_message" || !reflect.DeepEqual(c.Arguments, expected) || guards != writes {
			t.Fatalf("approved fields or guard changed: %#v", c)
		}
		if writes == 1 {
			if c.RequestState != "" || c.InputResponses != nil {
				t.Fatal("unsolicited confirmation")
			}
			return challenge
		}
		if writes > 2 || c.RequestState != "opaque" || !reflect.DeepEqual(c.InputResponses, object{"approval_choice": object{"action": "accept", "content": object{"approval_choice": "ALLOW_ONCE"}}}) {
			t.Fatal("confirmation not bound to original request")
		}
		return complete(accepted)
	}}
	ctx := WithSendGuard(context.Background(), func() bool { guards++; return true })
	ctx = WithConfirm(ctx, func(message string) bool {
		prompts++
		return strings.Contains(message, "send_message") && strings.Contains(message, account) && !strings.Contains(message, "opaque")
	})
	got, err := f.config().SendNew(ctx, account, newTo, newSubject, newBody)
	if got != "out1" || err != nil || guards != 2 || writes != 2 || prompts != 1 {
		t.Fatalf("got %q %v, %d guards, %d writes, %d prompts", got, err, guards, writes, prompts)
	}
}

func TestSendNewGuardsAndConsent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		calls int
	}{
		{"paused", ErrStale, 0}, {"pause-during-prompt", ErrStale, 1},
		{"declined", ErrDenied, 1}, {"unattended", ErrConfirmation, 1},
		{"unverified", ErrReconnect, 0}, {"wrong-email", ErrStale, 0}, {"wrong-subject", ErrStale, 0},
		{"read-only", ErrReconnect, 0}, {"missing-grant", ErrReconnect, 0},
		{"rotation-unsaved", ErrReconnect, 0}, {"canceled", context.Canceled, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			active := true
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx = WithSendGuard(ctx, func() bool { return active })
			if tc.name != "unattended" {
				ctx = WithConfirm(ctx, func(string) bool {
					if tc.name == "pause-during-prompt" {
						active = false
					}
					if tc.name == "canceled" {
						cancel()
					}
					return tc.name != "declined"
				})
			}
			f := fixture{t: t, result: func(toolCall) string { return challenge }}
			cfg := f.config()
			switch tc.name {
			case "paused":
				active = false
			case "unverified":
				f.identity = strings.Replace(identityJSON, "true", "false", 1)
			case "wrong-email":
				f.identity = strings.Replace(identityJSON, "owner", "other", 1)
			case "wrong-subject":
				f.identity = strings.Replace(identityJSON, "42", "43", 1)
			case "read-only":
				cfg.CanSend = false
			case "missing-grant":
				transport := cfg.transport
				cfg.transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
					if r.URL.String() == tokenURL {
						return okJSON(`{"access_token":"private-access","scope":"` + readScope + `"}`), nil
					}
					return transport.RoundTrip(r)
				})
			case "rotation-unsaved":
				f.rotation = "new-grant"
			}
			got, err := cfg.SendNew(ctx, account, newTo, newSubject, newBody)
			if got != "" || !errors.Is(err, tc.err) || len(f.tools) != tc.calls {
				t.Fatalf("got %q %v, %d requests", got, err, len(f.tools))
			}
		})
	}
}

func TestSendNewRefusesInvalidBeforeAnyNetwork(t *testing.T) {
	c := fixture{t: t}
	cfg := c.config()
	cfg.transport = fakeTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected HTTP request"); return nil, nil })
	for _, bad := range [][3]string{
		{newTo + ", extra@example.test", newSubject, newBody},
		{account, newSubject, newBody},
		{newTo, "Hello\nBcc: hidden@example.test", newBody},
		{newTo, newSubject, ""},
	} {
		if id, err := cfg.SendNew(context.Background(), account, bad[0], bad[1], bad[2]); id != "" || err == nil {
			t.Fatal("accepted invalid outgoing message")
		}
	}
}

func TestSendNewUncertainNeverRetries(t *testing.T) {
	for _, payload := range []string{
		"lost", complete(`{}`), complete(`{"id":"msg"}`), complete(`{"threadId":"thread"}`),
		complete(`{"id":"msg\n","threadId":"thread"}`), complete(`{"id":"msg","threadId":" "}`),
		complete(`{"id":"msg","threadId":"thread","sender":"other@example.test"}`),
		complete(`{"id":"msg","threadId":"thread","toRecipients":["other@example.test"]}`),
		complete(`{"id":"msg","threadId":"thread","bccRecipients":["other@example.test"]}`),
		complete(`{"id":"msg","threadId":"thread","labelIds":["DRAFT"]}`),
		complete(`{"id":"msg","threadId":"thread","subject":"Different"}`),
		`{"resultType":"unexpected"}`,
	} {
		f := fixture{t: t, result: func(toolCall) string { return payload }}
		id, err := f.config().SendNew(context.Background(), account, newTo, newSubject, newBody)
		if id != "" || !errors.Is(err, ErrUnknown) || len(f.tools) != 1 {
			t.Fatalf("unexpected result %q %v, %d requests", id, err, len(f.tools))
		}
	}
}

func TestSendNewPreservesSourceLinkAfterTokenRotation(t *testing.T) {
	const target = "Zoë+tech@example.test"
	const body = "Thoughts on this release? 👩‍💻\n\nhttps://example.test/news?id=1&source=timeline"
	var saved, checked bool
	f := fixture{t: t, rotation: "updated", result: func(c toolCall) string {
		if !saved || !checked || c.Name != "send_message" || c.Arguments["body"] != body ||
			!reflect.DeepEqual(c.Arguments["to"], []any{target}) {
			t.Fatal("grant was not saved and rechecked, or reviewed contents changed")
		}
		// A new conversation may use its first message ID for the thread too.
		return complete(`{"id":"msg1","threadId":"msg1","sender":"owner@example.test","toRecipients":["Zoë+tech@example.test"],"subject":"Café planning — 東京","labelIds":["SENT"]}`)
	}}
	ctx := WithTokenUpdate(context.Background(), func(v Config) error {
		saved = v.CanSend && v.Subject == "42" && v.RefreshToken == "updated"
		return nil
	})
	ctx = WithSendGuard(ctx, func() bool { checked = saved; return checked })
	id, err := f.config().SendNew(ctx, account, target, newSubject, body)
	if id != "msg1" || err != nil || len(f.tools) != 1 {
		t.Fatal(id, err)
	}
}
