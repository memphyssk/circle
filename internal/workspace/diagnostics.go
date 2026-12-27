package workspace

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"time"
)

// feedDiagnostic is intentionally a closed, flat projection. It contains no
// post text, people, links, screenshots, credentials or browser identifiers.
type feedDiagnostic struct {
	Version  string `json:"version"`
	Site     string `json:"site"`
	Lane     string `json:"lane"`
	Actual   string `json:"actual"`
	Tab      string `json:"tab"`
	Code     string `json:"code"`
	Deep     bool   `json:"deep"`
	Partial  bool   `json:"partial"`
	Failed   bool   `json:"failed"`
	Resumed  bool   `json:"resumed"`
	Elapsed  int    `json:"elapsedMs"`
	Read     int    `json:"readMs"`
	Seen     int    `json:"seen"`
	Known    int    `json:"known"`
	Fresh    int    `json:"fresh"`
	Skipped  int    `json:"skipped"`
	Returned int    `json:"returned"`
	Eligible int    `json:"eligible"`
	New      int    `json:"new"`
	Batches  int    `json:"batches"`
}

var diagnosticWord = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)
var diagnosticVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9_.-]+)?$`)

var diagnosticFields = map[string]bool{
	"version": true, "site": true, "lane": true, "actual": true, "tab": true,
	"code": true, "deep": true, "partial": true, "failed": true, "resumed": true,
	"elapsedMs": true, "readMs": true, "seen": true, "known": true, "fresh": true,
	"skipped": true, "returned": true, "eligible": true, "new": true, "batches": true,
}

func (s *Server) diagnosticsAllowed(now time.Time) bool {
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	if s.diagAt.IsZero() {
		s.diagAt = now
	}
	seconds := now.Sub(s.diagAt).Seconds()
	if seconds > 0 {
		s.diagTokens = minFloat(20, s.diagTokens+seconds)
		s.diagAt = now
	}
	if s.diagTokens < 1 {
		return false
	}
	s.diagTokens--
	return true
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func validDiagnostic(d feedDiagnostic) bool {
	if !diagnosticVersion.MatchString(d.Version) || (d.Site != "linkedin" && d.Site != "x") ||
		!diagnosticWord.MatchString(d.Lane) || !diagnosticWord.MatchString(d.Actual) ||
		!diagnosticWord.MatchString(d.Code) {
		return false
	}
	if d.Tab != "ready" && d.Tab != "missing" && d.Tab != "loading" && d.Tab != "discovering" &&
		d.Tab != "sleeping" && d.Tab != "unavailable" && d.Tab != "noAccess" && d.Tab != "noScript" &&
		d.Tab != "unidentified" && d.Tab != "signedOut" && d.Tab != "conflict" && d.Tab != "offline" &&
		d.Tab != "unknown" {
		return false
	}
	for _, n := range []int{d.Elapsed, d.Read, d.Seen, d.Known, d.Fresh, d.Skipped, d.Returned, d.Eligible, d.New, d.Batches} {
		if n < 0 || n > 1000000 {
			return false
		}
	}
	return d.Known <= d.Seen && d.Fresh <= d.Seen && d.Returned <= d.Seen && d.Eligible <= d.Returned
}

func (s *Server) diagnosticsHTTP(out http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.RawQuery != "" ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.diagnostics)) != 1 {
		http.Error(out, "unauthorized", http.StatusUnauthorized)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		http.Error(out, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	if !s.diagnosticsAllowed(time.Now()) {
		http.Error(out, "too many requests", http.StatusTooManyRequests)
		return
	}
	body := http.MaxBytesReader(out, r.Body, 2048)
	defer r.Body.Close()
	var raw map[string]json.RawMessage
	dec := json.NewDecoder(body)
	if err := dec.Decode(&raw); err != nil || len(raw) != len(diagnosticFields) {
		http.Error(out, "invalid report", http.StatusBadRequest)
		return
	}
	for key := range raw {
		if !diagnosticFields[key] {
			http.Error(out, "invalid report", http.StatusBadRequest)
			return
		}
	}
	var report feedDiagnostic
	encoded, _ := json.Marshal(raw)
	if json.Unmarshal(encoded, &report) != nil {
		http.Error(out, "invalid report", http.StatusBadRequest)
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		// A second JSON value or trailing non-whitespace is not a report.
		http.Error(out, "invalid report", http.StatusBadRequest)
		return
	}
	if !validDiagnostic(report) {
		http.Error(out, "invalid report", http.StatusBadRequest)
		return
	}
	level := "info"
	if report.Partial {
		level = "warn"
	}
	if report.Failed {
		level = "error"
	}
	log.Printf(`{"message":"circle_feed","level":%q,"version":%q,"site":%q,"lane":%q,"actual":%q,"tab":%q,"code":%q,"deep":%t,"partial":%t,"failed":%t,"resumed":%t,"elapsedMs":%d,"readMs":%d,"seen":%d,"known":%d,"fresh":%d,"skipped":%d,"returned":%d,"eligible":%d,"new":%d,"batches":%d}`,
		level, report.Version, report.Site, report.Lane, report.Actual, report.Tab, report.Code,
		report.Deep, report.Partial, report.Failed, report.Resumed, report.Elapsed, report.Read,
		report.Seen, report.Known, report.Fresh, report.Skipped, report.Returned, report.Eligible,
		report.New, report.Batches)
	out.WriteHeader(http.StatusNoContent)
}
