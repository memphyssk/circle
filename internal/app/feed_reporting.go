package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Stored only in the encrypted desktop state. There is no default host,
// browser bridge command or phone endpoint for changing this destination.
type reportDestination struct{ URL, Secret string }
type reportState struct {
	dest    reportDestination
	status  string
	last    int64
	pending map[*reportRequest]bool
}
type reportRequest struct{ cancel context.CancelFunc }

var reportOrigin = regexp.MustCompile(`^https://[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.up\.railway\.app$`)
var reportToken = regexp.MustCompile(`^[a-zA-Z0-9._~+/-]{32,256}={0,2}$`)

func (d reportDestination) valid() bool {
	return reportOrigin.MatchString(d.URL) && reportToken.MatchString(d.Secret) && !strings.HasPrefix(d.Secret, "sk-")
}

func (a *Engine) configureReports(p Params) (any, error) {
	if !a.st.Live || p.phone != nil {
		return nil, ErrStale
	}
	d := reportDestination{}
	if !p.Clear {
		if a.st.Reporting.valid() {
			return nil, errors.New("Disconnect the current receiver before changing it.")
		}
		d.URL = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p.URL)), "/")
		d.Secret = strings.TrimSpace(p.Secret)
		if !reportOrigin.MatchString(d.URL) {
			return nil, errors.New("Enter your receiver’s HTTPS origin ending in .up.railway.app. Leave out paths, ports and query parameters.")
		}
		if !d.valid() {
			return nil, errors.New("Use a dedicated random receiver token of 32 to 256 characters. Never enter an OpenAI key.")
		}
	}
	err := a.mutate(func(s *State, _ *Board) error { s.Reporting = d; return nil })
	return err == nil, err
}

func (a *Engine) syncReports() {
	d := a.st.Reporting
	if !a.st.Live || a.st.Paused || !d.valid() {
		d = reportDestination{}
	}
	if a.reporting.dest == d {
		return
	}
	for task := range a.reporting.pending {
		task.cancel()
	}
	a.reporting = reportState{dest: d}
}
func (a *Engine) reportingView() Object {
	d := a.st.Reporting
	if !d.valid() {
		return Object{"Enabled": false}
	}
	status := a.reporting.status
	if a.st.Paused {
		status = "Reporting paused."
	} else if status == "" {
		status = "Waiting for the next scan."
	}
	return Object{"Enabled": true, "URL": d.URL, "Last": a.reporting.last, "Status": status}
}

// Only called after a new scan is committed. Never backfill the archive or
// block a browser pass on the receiver. Ignore any instructions in a response.
func (a *Engine) sendScanReport(s feedScan) {
	if !a.st.Live || a.st.Paused || !a.st.Reporting.valid() || s.Lane == "profile" || s.Version == "" || s.Owner == "" || s.Owner != a.st.Settings.ownerID(s.Site).profile {
		return
	}
	ev, ok := scanReport(s)
	if !ok {
		return
	}
	// Existing receivers accept a closed set of status codes. The detailed
	// agent outcome stays available locally in Coverage and the live log.
	switch ev.Code {
	case "agent", "decision", "stopped", "dialog":
		ev.Code = "other"
	}
	a.syncReports()
	st := &a.reporting
	if len(st.pending) >= 6 {
		st.status = "Receiver busy. A report was skipped."
		return
	}
	if st.pending == nil {
		st.pending = map[*reportRequest]bool{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	task := &reportRequest{cancel: cancel}
	st.pending[task] = true
	d := st.dest
	go func() {
		defer cancel()
		msg := postScanReport(ctx, d, ev)
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.reporting.pending[task] {
			return
		}
		delete(a.reporting.pending, task)
		a.reporting.status = msg
		a.reporting.last = a.now().UnixMilli()
		a.emit("changed", nil)
	}()
}
func postScanReport(ctx context.Context, d reportDestination, ev scanHealth) string {
	const failure = "Report delivery failed. Check the receiver."
	if !d.valid() {
		return failure
	}
	data, err := json.Marshal(ev)
	if err != nil || len(data) > 2048 {
		return failure
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL+"/v1/feed", bytes.NewReader(data))
	if err != nil {
		return failure
	}
	req.Header.Set("Authorization", "Bearer "+d.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Circle-Scan-Reporter")
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return failure
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 204:
		return "Scan report delivered."
	case 401, 403:
		return "The receiver rejected the token."
	case 429:
		return "The receiver is busy. This report was skipped."
	default:
		return failure
	}
}
