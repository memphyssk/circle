package workspace

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiagnosticsReceiverValidatesAndAcceptsReport(t *testing.T) {
	dir := t.TempDir()
	_, db := testServer(t, dir)
	defer db.Close()
	s, err := NewWithDiagnostics(db, strings.Repeat("a", 64), strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"version":"0.38.44","site":"linkedin","lane":"agent","actual":"agent","tab":"ready","code":"other","deep":true,"partial":false,"failed":false,"resumed":true,"elapsedMs":1000,"readMs":900,"seen":3,"known":3,"fresh":1,"skipped":0,"returned":3,"eligible":3,"new":1,"batches":2}`
	request := httptest.NewRequest(http.MethodPost, "/v1/feed", bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer "+strings.Repeat("b", 64))
	request.Header.Set("Content-Type", "application/json")
	reply := httptest.NewRecorder()
	s.ServeHTTP(reply, request)
	if reply.Code != http.StatusNoContent {
		t.Fatalf("valid report status %d", reply.Code)
	}
}

func TestDiagnosticsReceiverRejectsBadAuthAndSchema(t *testing.T) {
	dir := t.TempDir()
	_, db := testServer(t, dir)
	defer db.Close()
	s, err := NewWithDiagnostics(db, strings.Repeat("a", 64), strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	valid := `{"version":"0.38.44","site":"x","lane":"forYou","actual":"forYou","tab":"ready","code":"other","deep":false,"partial":false,"failed":false,"resumed":false,"elapsedMs":0,"readMs":0,"seen":0,"known":0,"fresh":0,"skipped":0,"returned":0,"eligible":0,"new":0,"batches":0}`
	for _, test := range []struct {
		name, auth, content, want string
	}{
		{"auth", "Bearer " + strings.Repeat("a", 64), valid, "401"},
		{"media", "Bearer " + strings.Repeat("b", 64), valid, "415"},
		{"unknown", "Bearer " + strings.Repeat("b", 64), strings.TrimSuffix(valid, "}") + `,"extra":1}`, "400"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/feed", bytes.NewBufferString(test.content))
			request.Header.Set("Authorization", test.auth)
			if test.name != "media" {
				request.Header.Set("Content-Type", "application/json")
			}
			reply := httptest.NewRecorder()
			s.ServeHTTP(reply, request)
			if reply.Code != map[string]int{"400": 400, "401": 401, "415": 415}[test.want] {
				t.Fatalf("status %d", reply.Code)
			}
		})
	}
}
