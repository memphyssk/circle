package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/companion"
	"github.com/local/circle/internal/gmail"
)

func TestRemoteReviewSession(t *testing.T) {
	skipLegacyContract(t)
	s, db := testServer(t, t.TempDir())
	defer db.Close()
	var r serviceReview
	defer r.end()
	until := time.Now().Add(time.Minute).UnixMilli()
	queue := companion.Request{Action: "queue"}
	next := func(request phoneCall, success bool) {
		t.Helper()
		out, err := r.handle(s.engine, request)
		if (err == nil) != success || out.Error == success {
			t.Fatalf("request %d failed (%v)", request.Seq, err)
		}
		if success && request.Request.Action == "queue" && (!bytes.Contains(out.Result, []byte("Cards")) || bytes.Contains(out.Result, []byte("Config"))) {
			t.Fatal("incorrect projection")
		}
	}
	next(phoneCall{Session: 1, Seq: 1, Request: queue}, false)
	next(phoneCall{Session: 1, Seq: 2, Expires: until}, true)
	next(phoneCall{Session: 1, Seq: 3, Request: queue}, true)
	next(phoneCall{Session: 1, Seq: 3, Request: queue}, false)
	next(phoneCall{Session: 1, Seq: 4, Request: companion.Request{Action: "options"}}, false)
	next(phoneCall{Session: 2, Seq: 5, Expires: until}, true)
	next(phoneCall{Session: 1, Seq: 6, Request: queue}, false)
	next(phoneCall{Session: 2, Seq: 7, Request: queue}, true)
	if _, err := s.engine.Handle("pause", app.Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	next(phoneCall{Session: 2, Seq: 8, Request: queue}, false)
	next(phoneCall{Session: 3, Seq: 9, Expires: until}, false)
	if _, err := s.engine.Handle("pause", app.Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	next(phoneCall{Session: 2, Seq: 10, Request: queue}, false)
	next(phoneCall{Session: 4, Seq: 11, Expires: until}, true)
	r.end()
	next(phoneCall{Session: 4, Seq: 12, Request: queue}, false)
}
func TestArchiveTransport(t *testing.T) {
	s, db := testServer(t, t.TempDir())
	host := httptest.NewServer(s)
	w := dialTest(t, host.URL)
	defer closeTest(t, w, host, s, db)
	dir := t.TempDir()
	path := filepath.Join(dir, "Connections.csv")
	data := "First Name,Last Name,URL,Email Address,Company,Position,Connected On,Notes\nExample,Contact,https://www.linkedin.com/in/example-contact/,,Example,Designer,17 Dec 2026,\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := transmitArchive(w, "archivePreview", path); err != nil {
		t.Fatal(err)
	}
	out := rpc(t, w, "archivePreview", app.Params{Live: true})
	var res struct {
		File, ID string
		New      int
	}
	if json.Unmarshal(out, &res) != nil || res.New != 1 || res.File != "Connections.csv" || bytes.Contains(out, []byte(dir)) {
		t.Fatal("invalid preview")
	}
	rpc(t, w, "archiveCancel", app.Params{Live: true, ID: res.ID})
	if bytes.Contains(rpc(t, w, "state", app.Params{Live: true}), []byte("example-contact")) {
		t.Fatal("preview was persisted")
	}
	var u archiveUpload
	if u.append(json.RawMessage(`{"Name":"/data/secret","ID":"x"}`)) || u.append(json.RawMessage(`{"ID":"unknown"}`)) {
		t.Fatal("invalid upload")
	}
}

// Exercise the import through the desktop protocol, then recover a separate
// copy of a closed test volume. No Railway credentials or live data are used.
func TestArchiveReimportAfterVolumeRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Connections.csv")
	const profile = "https://www.linkedin.com/in/recovery-fixture/"
	data := "First Name,Last Name,URL,Email Address,Company,Position,Connected On\nExample,Contact," + profile + ",,Example,Designer,17 Dec 2025\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var personID string
	check := func(volume string, restored bool) {
		t.Helper()
		s, db := testServer(t, volume)
		h := httptest.NewServer(s)
		w := dialTest(t, h.URL)
		defer closeTest(t, w, h, s, db)
		verify := func() {
			t.Helper()
			var state struct {
				People  []app.Person
				History []app.Entry
			}
			if json.Unmarshal(rpc(t, w, "state", app.Params{Live: true}), &state) != nil || len(state.People) != 1 || len(state.History) == 0 {
				t.Fatal("expected one contact and a durable import history")
			}
			p := state.People[0]
			if p.Profile != profile || p.ID == "" || p.Export == nil || p.Export.Position != "Designer" {
				t.Fatal("missing contact identity or source fields")
			}
			if restored && (personID != p.ID || !p.Star || p.Note != "Personal note") {
				t.Fatal("lost contact identity or owner edits")
			}
			personID = p.ID
		}
		if restored {
			verify()
		}
		if err := transmitArchive(w, "archivePreview", path); err != nil {
			t.Fatal(err)
		}
		var plan struct {
			ID            string
			New, Existing int
		}
		if json.Unmarshal(rpc(t, w, "archivePreview", app.Params{Live: true}), &plan) != nil || plan.ID == "" ||
			plan.New+plan.Existing != 1 || (plan.Existing == 1) != restored {
			t.Fatal("unexpected preview")
		}
		rpc(t, w, "archiveCommit", app.Params{Live: true, ID: plan.ID, Text: "connections"})
		verify()
		if !restored {
			rpc(t, w, "person", app.Params{Live: true, ID: personID, Name: "Example Contact", Profile: profile, Note: "Personal note"})
			rpc(t, w, "star", app.Params{Live: true, ID: personID})
		}
	}
	original := filepath.Join(dir, "original")
	check(original, false)
	clone := filepath.Join(dir, "recovered")
	if err := os.Mkdir(clone, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(clone, os.DirFS(original)); err != nil {
		t.Fatal(err)
	}
	check(clone, true)
}

func TestGoogleReplyCorrelation(t *testing.T) {
	s, db := testServer(t, t.TempDir())
	h := httptest.NewServer(s)
	w := dialTest(t, h.URL)
	defer closeTest(t, w, h, s, db)
	g := &googleSession{done: make(chan struct{}), w: s.active.Load()}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, subject := range []string{"wrong", "owner"} {
		result := make(chan bool, 1)
		go func() {
			saved, email, e := (googleLogin{"req", g}).Mail(ctx, gmail.Config{ClientID: "example.apps.googleusercontent.com", Subject: "owner", RefreshToken: "old-private"}, false)
			result <- e == nil && email == "person@example.com" && saved.RefreshToken == "new" && !saved.CanSend
		}()
		m, e := w.read()
		if e != nil || m.Kind != "google" || bytes.Contains(m.Body, []byte("old-private")) {
			t.Fatal("grant request")
		}
		for _, id := range []string{"not-req", "req"} {
			b, _ := json.Marshal(googleReply{ID: id, Subject: subject, RefreshToken: "new", Email: "person@example.com"})
			g.receive(b)
		}
		if ok := <-result; ok != (subject == "owner") {
			t.Fatal("identity")
		}
	}
}
