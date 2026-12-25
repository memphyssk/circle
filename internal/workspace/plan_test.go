package workspace

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/siwc"
)

func TestPlanRequiresOneFreshMacIntent(t *testing.T) {
	var pending sync.Map
	q := planRequest{ID: "first", Attempt: siwc.HostID(), Host: siwc.HostID()}
	if q.consume(&pending) {
		t.Fatal("unprompted sign in")
	}
	set := func(id string, d time.Duration) { pending.Store(q.ID, &planIntent{id, time.Now().Add(d)}) }
	set("", -time.Second)
	if q.consume(&pending) {
		t.Fatal("expired intent")
	}
	set("another", time.Second)
	if q.consume(&pending) {
		t.Fatal("wrong registration")
	}
	set("", time.Second)
	if !q.consume(&pending) || q.consume(&pending) {
		t.Fatal("sign in intent replay")
	}
	q.Client = "invalid"
	set("", time.Second)
	if q.consume(&pending) {
		t.Fatal("unexpected client")
	}
	q.Account, q.Subject = "one", "demo"
	set("one", time.Second)
	if !q.consume(&pending) {
		t.Fatal("valid selection rejected")
	}
	q.Host = "https://other.invalid"
	set("one", time.Second)
	if q.consume(&pending) {
		t.Fatal("invalid host")
	}
}

func TestHostedPlanRegistration(t *testing.T) {
	dir := t.TempDir()
	const subject = "PRIVATE-user"
	const identity = "PRIVATE-identity"
	const renewal = "PRIVATE-renewal"
	const access = "PRIVATE-access"
	const client = "test_client"
	var host string
	for round := 0; round < 2; round++ {
		func() {
			s, db := testServer(t, dir)
			h := httptest.NewServer(s)
			w := dialTest(t, h.URL)
			defer closeTest(t, w, h, s, db)
			check := func(raw []byte) {
				for _, v := range []string{identity, access, renewal, subject, client} {
					if bytes.Contains(raw, []byte(v)) {
						t.Fatal("private value in UI response or volume", round)
					}
				}
			}
			if round == 0 {
				var status struct{ Live bool }
				if json.Unmarshal(rpc(t, w, "state", app.Params{}), &status) != nil {
					t.Fatal("state")
				}
				if !status.Live {
					rpc(t, w, "workspace", app.Params{})
				}
			}
			p := app.Params{Live: true}
			if round == 1 {
				p.ID = "one"
			}
			if err := w.send("desktop", app.Object{"id": "login", "method": "astraLogin", "params": p}); err != nil {
				t.Fatal(err)
			}
			var q planRequest
			ok := false
			for i := 0; i < 16 && !(ok && q.ID != ""); i++ {
				msg, err := w.read()
				if err != nil {
					t.Fatal(err)
				}
				if msg.Kind == "plan" {
					if json.Unmarshal(msg.Body, &q) != nil || q.ID != "login" || q.Account != p.ID || !planHost.MatchString(q.Host) || !planHost.MatchString(q.Attempt) {
						t.Fatal("bad sign-in prompt")
					}
					if round == 0 {
						host = q.Host
					} else if q.Host != host || q.Subject != subject || q.Client != client {
						t.Fatal("registration lost on restart")
					}
					for _, v := range []string{identity, access, renewal} {
						if bytes.Contains(msg.Body, []byte(v)) {
							t.Fatal("service sent credentials back to Mac")
						}
					}
				} else if msg.Kind == "desktop" {
					check(msg.Body)
					var out struct{ ID, Error string }
					if json.Unmarshal(msg.Body, &out) == nil && out.ID == "login" {
						if out.Error != "" {
							t.Fatal(out.Error)
						}
						ok = true
					}
				}
			}
			if !ok || q.ID == "" {
				t.Fatal("missing account request")
			}
			// Identity-only is intentional. No inference or external request is possible.
			grant := siwc.Session{ID: "one", ClientID: client, Subject: subject, Identity: identity, Access: access, Refresh: renewal, Scope: "openid", Available: true}
			if round == 1 {
				grant.Subject = "different"
			}
			if w.send("plan", planReply{Attempt: siwc.HostID(), Grant: grant}) != nil || w.send("plan", planReply{Attempt: q.Attempt, Grant: grant}) != nil {
				t.Fatal("reply")
			}
			deadline := time.Now().Add(4 * time.Second)
			for {
				raw := rpc(t, w, "state", p)
				check(raw)
				var st struct {
					Astra struct {
						Busy, Enabled, Plan bool
						Notice              string
						Accounts            []struct {
							ID                 string
							Available, Granted bool
						}
					}
				}
				if json.Unmarshal(raw, &st) != nil {
					t.Fatal("bad desktop status")
				}
				if !st.Astra.Busy {
					v := st.Astra
					if v.Enabled || v.Plan || len(v.Accounts) != 1 || v.Accounts[0].ID != "one" || v.Accounts[0].Available || v.Accounts[0].Granted || v.Notice == "" {
						t.Fatal("identity alone granted plan access or overwritten registration")
					}
					if round == 1 && v.Notice != errPlanLogin.Error() {
						t.Fatal("account substitution")
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("pending login never finished")
				}
				time.Sleep(time.Millisecond * 10)
			}
			check(rpc(t, w, "logTail", p))
		}()
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{subject, identity, access, renewal} {
			if bytes.Contains(data, []byte(v)) {
				t.Fatal("plaintext session")
			}
		}
	}
}
