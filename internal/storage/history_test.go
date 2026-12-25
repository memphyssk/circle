package storage

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestOnlineHistoryRestartAndRollback(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{22}, 32)
	open := func() *Store {
		db, e := OpenService(dir, key)
		if e != nil {
			t.Fatal(e)
		}
		return db
	}
	db := open()
	board := map[string]any{"History": []string{"before"}, "Media": strings.Repeat("X", 160000)}
	v := map[string]any{"Settings": "do not preserve", "Real": board}
	raw, _ := json.Marshal(board)
	if err := db.Save(v); err != nil {
		t.Fatal(err)
	}
	v["Settings"] = "new secret"
	if err := db.Save(v); err != nil {
		t.Fatal(err)
	}
	if _, e := db.db.Exec("CREATE TRIGGER blocked BEFORE UPDATE ON state BEGIN SELECT RAISE(FAIL,'blocked'); END"); e != nil {
		t.Fatal(e)
	}
	board["History"] = []string{"after"}
	if db.Save(v) == nil {
		t.Fatal("missing failure")
	}
	counts, err := db.HistoryCounts()
	if err != nil || counts["boards"] != 1 {
		t.Fatal(counts, err)
	}
	if _, e := db.db.Exec("DROP TRIGGER blocked"); e != nil {
		t.Fatal(e)
	}
	if err = db.Save(v); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = open()
	defer db.Close()
	if e := db.Load(&v); e != nil {
		t.Fatal(e)
	}
	counts, err = db.HistoryCounts()
	if err != nil || counts["boards"] != 2 {
		t.Fatal(counts, err)
	}
	b, e := db.BoardAt(1)
	if e != nil || !bytes.Equal(b, raw) || bytes.Contains(b, []byte("secret")) {
		t.Fatal("old board", e)
	}
	if b, e = db.BoardAt(2); e != nil || !bytes.Contains(b, []byte("after")) {
		t.Fatal("new board", e)
	}
	if _, err = db.db.Exec("UPDATE board_versions SET body=zeroblob(55) WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, e = db.BoardAt(1); e == nil {
		t.Fatal("corrupt history accepted")
	}
}

func TestFeedRetentionArchive(t *testing.T) {
	db, e := OpenService(t.TempDir(), bytes.Repeat([]byte{9}, 32))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	k := strings.Repeat("2", 64)
	for _, v := range []string{"1", "1", "2"} {
		if e = db.FeedPut(map[string][]byte{k: []byte(v)}, map[string]int64{k: 1}); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.FeedPrune(2, nil); e != nil {
		t.Fatal(e)
	}
	for seq, want := range []string{"1", "2"} {
		got, err := db.ArchivedFeed(int64(seq + 1))
		if err != nil || string(got) != want {
			t.Fatal(err, string(got))
		}
	}
	if e = db.FeedPrune(2, []string{k}); e != nil {
		t.Fatal(e)
	}
	if _, e = db.ArchivedFeed(1); e == nil {
		t.Fatal("retained explicitly removed feed")
	}
}

func TestRecoveryDrillLeavesLiveStoreUnmodified(t *testing.T) {
	db, e := OpenService(t.TempDir(), bytes.Repeat([]byte{9}, 32))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Save(map[string]any{"Real": map[string]string{"note": "private"}}); e != nil {
		t.Fatal(e)
	}
	k := strings.Repeat("3", 64)
	for _, v := range []string{"1", "2"} {
		if e = db.FeedPut(map[string][]byte{k: []byte(v)}, map[string]int64{k: 1}); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.RecordCheck(11, true, json.RawMessage("{}")); e != nil {
		t.Fatal(e)
	}
	orig := db.Revision()
	counts, e := db.RecoveryDrill()
	if e != nil || counts["verifiedFeed"] != 1 || counts["verifiedOlderFeed"] != 1 || counts["verifiedBoard"] != 1 || counts["verifiedChecks"] != 1 || orig != db.Revision() {
		t.Fatal(counts, e)
	}
	if _, e = db.db.Exec("UPDATE feed_versions SET body=zeroblob(55)"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.RecoveryDrill(); e == nil {
		t.Fatal("corrupt historical row passed")
	}
}
