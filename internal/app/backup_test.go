package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/local/circle/internal/storage"
)

const backupTestHost = "https://circle-test.up.railway.app"

var testCloudParams = Params{Live: true, URL: backupTestHost, Secret: strings.Repeat("Z", 50), Data: strings.Repeat("H", 48), Key: strings.Repeat("3a", 32)}

type testBucket struct {
	sync.Mutex
	data      []byte
	version   backupVersion
	puts      int
	loseReply bool
}

func (s *testBucket) RoundTrip(r *http.Request) (*http.Response, error) {
	s.Lock()
	defer s.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testCloudParams.Secret || r.URL.Scheme != "https" || r.URL.Host != "circle-test.up.railway.app" {
		return nil, fmt.Errorf("unauthorized")
	}
	v := []backupVersion{}
	if s.version.ID != "" {
		v = append(v, s.version)
	}
	var raw []byte
	code := 200
	switch {
	case r.Method == "PUT" && r.URL.Path == "/v1/backups":
		s.puts++
		parent := r.Header.Get("X-Circle-Parent")
		if (s.version.ID == "" && parent != "empty") || (s.version.ID != "" && s.version.ID != parent) {
			code = 409
			break
		}
		s.data, _ = io.ReadAll(r.Body)
		s.version = backupVersion{digest(s.data), len(s.data), time.Now().UnixMilli()}
		raw, _ = json.Marshal(s.version)
		code = 201
		if s.loseReply {
			s.loseReply = false
			return nil, fmt.Errorf("lost reply")
		}
	case r.Method == "GET" && r.URL.Path == "/v1/backups":
		raw, _ = json.Marshal(map[string]any{"versions": v})
	case r.Method == "GET" && r.URL.Path == "/v1/backups/"+s.version.ID:
		raw = s.data
	default:
		code = 404
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(raw))}, nil
}
func testBackupApp(t *testing.T, bucket *testBucket) (*Engine, *storage.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "profile")
	t.Setenv("CIRCLE_HOME", dir)
	db, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	a, err := New(db, func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Handle("state", Params{}); err != nil {
		t.Fatal(err)
	}
	a.backup.transport = bucket
	if !a.freshForRestore() {
		t.Fatalf("new workspace not eligible for restore. last=%+v", a.st.Real.Last)
	}
	return a, db
}
func waitBackup(t *testing.T, a *Engine) {
	t.Helper()
	for i := 0; i < 500; i++ {
		a.mu.Lock()
		done := a.backup.cancel == nil
		a.mu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("worker never finished")
}
func TestBackupAndFreshMac(t *testing.T) {
	bucket := &testBucket{}
	a, db := testBackupApp(t, bucket)
	cfg := &a.st.Settings
	cfg.AIKey = "private-api-key"
	cfg.OpenAI.HostID = "private-ai-host"
	cfg.Gmail.RefreshToken = "private-refresh"
	cfg.Calendar.ClientSecret = "private-cal"
	cfg.XInstallation = "private-install"
	cfg.XAccount = "https://x.com/owner"
	cfg.Style = "Dry and incisive"
	cfg.Auto = true
	cfg.XWrite = true
	a.st.Real.People = []Person{{Name: "Linden Example", Star: true}}
	a.st.Real.Cards = []Card{{ID: id(), Status: "approved", Body: "Private draft", Day: day(a.now()), ApprovedHash: "intent", At: 1234}, {ID: id(), Status: "sending", Day: day(a.now())}}
	now := time.Now().UnixMilli()
	post := feedPost{Site: "x", Owner: cfg.XAccount, Observation: Observation{Seen: now, Text: "Stored only in archive", URL: "https://x.com/author/status/900"}, Extra: &feedExtra{}}
	k := feedKey("x", cfg.XAccount, post.URL)
	raw, _ := json.Marshal(feedRecord{Post: &post})
	if err := db.FeedPut(map[string][]byte{k: raw}, map[string]int64{k: now}); err != nil {
		t.Fatal(err)
	}
	p := testCloudParams
	if _, err := a.Handle("backupConnect", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if !bucket.version.valid() || a.st.Backup.Head != bucket.version.ID {
		t.Fatalf("no backup. %q", a.backup.message)
	}
	if bytes.Contains(bucket.data, []byte("Linden")) {
		t.Fatal("plaintext in ciphertext")
	}
	view, _ := a.Handle("state", Params{})
	state, _ := json.Marshal(view)
	cipher, _ := backupCipher(p.Key)
	plain, err := cipher.Open(nil, bucket.data[:12], bucket.data[12:], []byte(backupFormat))
	if err != nil {
		t.Fatal(err)
	}
	stream, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-api-key", "private-ai-host", "private-refresh", "private-cal", "private-install", p.Secret, p.Key, p.Data} {
		if bytes.Contains(state, []byte(secret)) || bytes.Contains(decoded, []byte(secret)) {
			t.Fatal("credential escaped")
		}
	}
	p.ID = bucket.version.ID
	if _, err = a.Handle("backupRestore", p); err == nil {
		t.Fatal("overwriting existing workspace")
	}
	b, second := testBackupApp(t, bucket)
	result, err := b.Handle("backupList", p)
	if err != nil || !result.(Object)["Fresh"].(bool) {
		t.Fatal(result, err)
	}
	before := second.Revision()
	bad := p
	bad.Key = strings.Repeat("d", 64)
	if _, err = b.Handle("backupRestore", bad); err == nil || second.Revision() != before {
		t.Fatal("invalid key accepted")
	}
	if _, err = b.Handle("backupRestore", p); err != nil {
		t.Fatal(err)
	}
	var saved State
	if err := second.Load(&saved); err != nil {
		t.Fatal(err)
	}
	got, err := second.FeedGet(k)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatal("lost encrypted feed row", err)
	}
	if len(saved.Real.People) != 1 || !saved.Real.People[0].Star || saved.Real.People[0].Name != "Linden Example" || saved.Settings.Style != cfg.Style || saved.Real.Cards[0].Status != "review" || saved.Real.Cards[0].At != 0 || saved.Real.Cards[1].Status != "unknown" || saved.Settings.Auto || saved.Settings.XWrite || saved.Settings.AIKey != "" || saved.Settings.XInstallation != "" || !saved.Reporting.valid() {
		t.Fatal("incorrect restored workspace")
	}
	if !b.st.Live || len(b.feed.posts) != 1 {
		t.Fatal("feed unavailable")
	}
	contents, _ := os.ReadFile(filepath.Join(os.Getenv("CIRCLE_HOME"), "circle.sqlite3"))
	if bytes.Contains(contents, []byte("Linden")) || bytes.Contains(contents, []byte(p.Key)) {
		t.Fatal("local restoration was not encrypted")
	}
}
func TestBackupAckAndConcurrentWriter(t *testing.T) {
	bucket := &testBucket{loseReply: true}
	a, _ := testBackupApp(t, bucket)
	p := testCloudParams
	if _, err := a.Handle("backupConnect", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if a.st.Backup.Pending != bucket.version.ID || a.st.Backup.Head != "" {
		t.Fatal("uncertain write lost")
	}
	if _, err := a.Handle("backupNow", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if a.st.Backup.Pending != "" || a.st.Backup.Head != bucket.version.ID {
		t.Fatal("lost reply not recovered", a.backup.message)
	}
	count := bucket.puts
	if _, err := a.Handle("backupNow", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if bucket.puts != count {
		t.Fatal("unchanged state re-uploaded")
	}
	bucket.version.ID = strings.Repeat("8", 64)
	if _, err := a.Handle("backupNow", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if !a.st.Backup.Conflict || bucket.puts != count {
		t.Fatal("external writer not detected")
	}
}
func TestBackupArchiveRejectsInvalidFinalRecord(t *testing.T) {
	a, db := testBackupApp(t, &testBucket{})
	v := db.Revision()
	var buf bytes.Buffer
	zip := gzip.NewWriter(&buf)
	fmt.Fprintln(zip, `{"Version":1,"Real":{"People":[{"Name":"invalid-import"}]}}`)
	fmt.Fprintln(zip, `{"Key":"not-a-hash","At":1,"Body":{"Scan":{"Owner":"x"}}}`)
	zip.Close()
	key := testCloudParams.Key
	cipher, _ := backupCipher(key)
	nonce := bytes.Repeat([]byte{1}, cipher.NonceSize())
	blob := cipher.Seal(nonce, nonce, buf.Bytes(), []byte(backupFormat))
	restored := State{Version: 1}
	if err := recoverBackup(db, v, &restored, key, blob); err == nil {
		t.Fatal("accepted invalid feed record")
	}
	var s State
	if err := db.Load(&s); err != nil || len(s.Real.People) > 0 || v != db.Revision() {
		t.Fatal("partial recovery", err)
	}
	blob[35] ^= 1
	if err := recoverBackup(db, v, &restored, key, blob); err != errBackupInvalid {
		t.Fatal("accepted modification")
	}
	a.st.Real.People = []Person{{Name: "Private"}}
	if a.freshForRestore() {
		t.Fatal("restoring over contact data")
	}
}
func TestBackupTransportOriginAndScope(t *testing.T) {
	a, _ := testBackupApp(t, &testBucket{})
	p := testCloudParams
	for _, u := range []string{"http://cloud.up.railway.app", "https://cloud.up.railway.app.example.org", "https://cloud.up.railway.app/#test", "https://root@cloud.up.railway.app", "https://127.0.0.1"} {
		c := cloudClient{u, p.Secret, nil}
		if _, err := c.list(context.Background()); err == nil {
			t.Fatal("accepted unsafe origin")
		}
	}
	p.phone = &phoneSession{}
	if _, err := a.backupCommand("backupKey", p); err == nil {
		t.Fatal("accepted phone")
	}
	p = testCloudParams
	p.Data = p.Secret
	if _, err := a.Handle("backupConnect", p); err == nil {
		t.Fatal("permitted key reuse")
	}
}
func TestBackupResumeWithRecoveryFile(t *testing.T) {
	bucket := &testBucket{}
	a, _ := testBackupApp(t, bucket)
	p := testCloudParams
	if _, err := a.Handle("backupConnect", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	first := bucket.version.ID
	if _, err := a.Handle("backupDisconnect", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	if a.st.Backup.Secret != "" || a.st.Backup.Key != "" || a.st.Reporting.valid() {
		t.Fatal("keys still present")
	}
	p.ID = first
	v, err := a.Handle("backupList", p)
	if err != nil || !v.(Object)["Resume"].(bool) {
		t.Fatal(v, err)
	}
	if _, err := a.Handle("backupConnect", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	if a.st.Backup.Conflict || a.st.Backup.Head == "" {
		t.Fatal(a.backup.message)
	}
}

func TestBackupSchedulesChangedDataAndRespectsPause(t *testing.T) {
	bucket := &testBucket{}
	a, _ := testBackupApp(t, bucket)
	now := time.Now()
	a.now = func() time.Time { return now }
	p := testCloudParams
	if _, err := a.Handle("backupConnect", p); err != nil {
		t.Fatal(err)
	}
	waitBackup(t, a)
	before := bucket.puts
	if err := a.mutate(func(s *State, b *Board) error { b.People = append(b.People, Person{Name: "Changed"}); return nil }); err != nil {
		t.Fatal(err)
	}
	check := func() { a.mu.Lock(); a.scheduleBackup(); a.mu.Unlock(); waitBackup(t, a) }
	now = now.Add(14 * time.Minute)
	check()
	if bucket.puts != before {
		t.Fatal("uploaded too early")
	}
	now = now.Add(2 * time.Minute)
	check()
	if bucket.puts != before+1 {
		t.Fatal("no automatic upload", a.backup.message)
	}
	if _, err := a.Handle("backupPause", Params{Live: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.mutate(func(s *State, b *Board) error { b.Samples = "After pause"; return nil }); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	check()
	if bucket.puts != before+1 {
		t.Fatal("uploaded while paused")
	}
	if _, err := a.Handle("backupPause", Params{Live: true}); err != nil {
		t.Fatal(err)
	}
	check()
	if bucket.puts != before+2 {
		t.Fatal("missed offline change")
	}
}
