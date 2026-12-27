package workspace

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/companion"
)

// Exercise the hosted path for file imports and a meeting follow-up.
// The temporary workspace has no browser, provider account or scheduler.
func TestHostedSourcesCalendarAndReview(t *testing.T) {
	skipLegacyContract(t)
	dir := t.TempDir()
	_, db := testServer(t, dir)
	if err := db.Save(app.State{Live: true, Version: 1, Settings: app.Config{Account: "https://www.linkedin.com/in/fixture-owner/", Posts: 1, MonitorMinutes: 120}}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, db := testServer(t, dir)
	h := httptest.NewServer(s)
	w := dialTest(t, h.URL)
	call := func(method string, p app.Params) json.RawMessage {
		t.Helper()
		p.Live = true
		return rpc(t, w, method, p)
	}
	upload := func(kind, name, data string) json.RawMessage {
		t.Helper()
		var id string
		if json.Unmarshal(call("sourcesBegin", app.Params{}), &id) != nil || id == "" {
			t.Fatal("no staging ID")
		}
		for offset := 0; offset < len(data); {
			end := min(len(data), offset+37)
			part := base64.StdEncoding.EncodeToString([]byte(data[offset:end]))
			var n int
			if json.Unmarshal(call("sourcesPart", app.Params{ID: id, Data: part, Rev: offset}), &n) != nil || n != end {
				t.Fatal("bad offset")
			}
			offset = n
		}
		return call("sourcesImport", app.Params{Kind: kind, ID: id, Name: name, Rev: len(data)})
	}
	const note = "Private bench notes 🧰 on isolating startup delays from processing time."
	const message = "Check the warmup interval."
	preview := upload("Note", "sample.md", note)
	if !bytes.Contains(preview, []byte(note)) || bytes.Contains(call("state", app.Params{}), []byte(note)) {
		t.Fatal("preview was lost or saved prematurely")
	}
	call("sourcesNote", app.Params{Title: "Lab notebook", Text: note})
	chat := `{"name":"Training chat","id":123,"messages":[{"id":44,"type":"message","date_unixtime":"1760000000","from":"Jo","from_id":"user2","text":"Check the warmup interval."}]}`
	for i := 0; i < 2; i++ {
		upload("Telegram", "result.json", chat)
	}
	contact := app.Params{Name: "Jo Smith", Email: "jo@example.org", Profile: "https://www.linkedin.com/in/jo-smith/"}
	call("person", contact)
	now := time.Now()
	file := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:fixture-meeting\nDTSTART:" + now.Add(-2*time.Hour).UTC().Format("20060102T150405Z") + "\nSUMMARY:Benchmark review\nATTENDEE:mailto:jo@example.org\nEND:VEVENT\nEND:VCALENDAR"
	call("agendaImport", app.Params{Text: file})
	type view struct {
		People  []app.Person
		Sources struct{ Records []struct{ ID, Kind string } }
		Agenda  struct {
			Items []struct{ ID, Revision, Note string }
		}
		Cards []app.Card
	}
	read := func() view {
		t.Helper()
		var v view
		if json.Unmarshal(call("state", app.Params{}), &v) != nil || len(v.People) != 1 || len(v.Agenda.Items) != 1 || len(v.Sources.Records) != 2 {
			t.Fatal("missing or duplicate imported record")
		}
		return v
	}
	v := read()
	if len(v.Cards) != 0 {
		t.Fatal("calendar import initiated follow-up")
	}
	event := v.Agenda.Items[0]
	contact.ID, contact.Data, contact.Text = event.ID, event.Revision, "Meeting notes for synthetic event"
	call("agendaNote", contact)
	contact.OtherID, contact.Body = v.People[0].ID, "Thanks for the discussion. What should we measure next?"
	call("agendaFollowup", contact)
	v = read()
	if len(v.Cards) != 1 || v.Cards[0].Status != "review" || v.Cards[0].Profile != contact.Profile {
		t.Fatal("expected unsent follow-up")
	}
	closeTest(t, w, h, s, db)
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{note, message, contact.Body, contact.Text, contact.Email} {
			if bytes.Contains(data, []byte(raw)) {
				t.Fatal("plaintext in service volume")
			}
		}
	}
	s, db = testServer(t, dir)
	h = httptest.NewServer(s)
	w = dialTest(t, h.URL)
	defer closeTest(t, w, h, s, db)
	v = read()
	if v.Agenda.Items[0].Note != contact.Text || len(v.Cards) != 1 || v.Cards[0].Body != contact.Body {
		t.Fatal("meeting state not restored")
	}
	for _, r := range v.Sources.Records {
		data := call("sourcesShow", app.Params{ID: r.ID})
		if r.Kind == "Note" && !bytes.Contains(data, []byte(note)) || r.Kind == "Telegram" && bytes.Count(data, []byte(message)) != 1 {
			t.Fatal("wrong note or duplicate chat message")
		}
	}
	// Use the real server's paired-review wire protocol. No phone or
	// LAN listener is involved in this test.
	seq := uint64(0)
	mobile := func(expires int64, r companion.Request, allow bool) json.RawMessage {
		t.Helper()
		seq++
		if err := w.send("phone", phoneCall{Seq: seq, Session: 1, Expires: expires, Request: r}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 24; i++ {
			packet, err := w.read()
			if err != nil {
				t.Fatal(err)
			}
			if packet.Kind != "phone" {
				continue
			}
			var out phoneAnswer
			if json.Unmarshal(packet.Body, &out) != nil || out.Seq != seq || out.Session != 1 || out.Error == allow {
				t.Fatal("incorrect phone response", seq)
			}
			return out.Result
		}
		t.Fatal("no phone response")
		return nil
	}
	mobile(time.Now().Add(time.Minute).UnixMilli(), companion.Request{}, true)
	queue := companion.Request{Action: "queue"}
	projected := mobile(0, queue, true)
	if !bytes.Contains(projected, []byte(contact.Body)) || bytes.Contains(projected, []byte(contact.Text)) || bytes.Contains(projected, []byte(note)) || bytes.Contains(projected, []byte(message)) {
		t.Fatal("invalid review projection")
	}
	c := v.Cards[0]
	mobile(0, companion.Request{Action: "deny", ID: c.ID, Rev: c.Rev + 1, Day: c.Day}, false)
	call("agendaClearFile", app.Params{})
	if bytes.Contains(mobile(0, queue, true), []byte(contact.Body)) {
		t.Fatal("removed event left a pending card")
	}
	mobile(0, companion.Request{Action: "approve", ID: c.ID, Rev: c.Rev, Day: c.Day}, false)
	mobile(0, companion.Request{}, true)
	mobile(0, queue, false)
}
