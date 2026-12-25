package workspace

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/local/circle/internal/app"
	"github.com/local/circle/internal/storage"
)

type checkStore interface {
	RecordCheck(int64, bool, json.RawMessage) error
	StartFollowup(int64, json.RawMessage) error
	FollowupStart() (int64, error)
	ReadChecks(func(int64, json.RawMessage) error) error
	HistoryCounts() (map[string]int64, error)
	RecoveryDrill() (map[string]int64, error)
	BoardAt(int64) (json.RawMessage, error)
	ArchivedFeed(int64) (json.RawMessage, error)
}

func (s *Server) health() app.Health {
	h := s.engine.Health()
	h.Desktop = s.active.Load() != nil
	h.Independent = s.independent.Load()
	return h
}
func (s *Server) record(start bool) error { return s.recordWindow(start, false) }
func (s *Server) recordWindow(start, followup bool) error {
	if s.store == nil {
		return errors.New("checks unavailable")
	}
	h := s.health()
	if start && (!h.Live || !h.Auto || h.Paused || !h.Writer || h.FeedDisabled || h.StorageBlocked || !h.PairedLinkedIn || !h.PairedX || h.Bridge != h.Version || !h.Independent) {
		return errors.New("browser is not ready")
	}
	b, e := json.Marshal(h)
	if e != nil {
		return e
	}
	if followup {
		if h.Busy > 0 || h.Unknown > 0 || h.PartialDeliveries > 0 || h.FailedDeliveries > 0 || h.Overdue > 0 || h.Queued > 0 || h.LinkedIn != "ready" || h.X != "ready" {
			return errors.New("unresolved work")
		}
		return s.store.StartFollowup(time.Now().UnixMilli(), b)
	}
	return s.store.RecordCheck(time.Now().UnixMilli(), start, b)
}

type cycleReport struct {
	Start, Due, Last, MaxGapMs                                         int64
	State                                                              string
	Samples, DesktopClosed, Impaired, ConsecutiveImpaired, WorstStreak int
	Successful, Failed, Partial, Recovered, Unresolved                 map[string]int
	Latest                                                             app.Health
	History                                                            map[string]int64
	Recent                                                             []app.ScanCheck
}

func (s *Server) report(now int64) (cycleReport, error) { return s.windowReport(now, false) }
func (s *Server) windowReport(now int64, followup bool) (cycleReport, error) {
	r := cycleReport{State: "idle", Successful: map[string]int{}, Failed: map[string]int{}, Partial: map[string]int{}, Recovered: map[string]int{}, Unresolved: map[string]int{}}
	var start int64
	if followup {
		var err error
		start, err = s.store.FollowupStart()
		if err != nil || start == 0 {
			return r, err
		}
	}
	seen := map[string]bool{}
	err := s.store.ReadChecks(func(at int64, data json.RawMessage) error {
		if at < start || r.Due > 0 && r.Last >= r.Due {
			return nil
		}
		var h app.Health
		if e := json.Unmarshal(data, &h); e != nil {
			return e
		}
		if r.Start == 0 {
			r.Start = at
			r.Due = at + storage.TrialDuration.Milliseconds()
			r.State = "running"
		} else {
			r.MaxGapMs = max(r.MaxGapMs, at-r.Last)
		}
		r.Last = at
		r.Samples++
		if !h.Desktop && h.Independent {
			r.DesktopClosed++
		}
		if !h.Live || !h.Auto || h.FeedDisabled || h.Paused || !h.Writer || !h.PairedX || !h.PairedLinkedIn || h.Bridge != h.Version || !h.Independent || h.StorageBlocked || h.Overdue > 0 || h.Unknown > 0 || h.FailedDeliveries > 0 || h.PartialDeliveries > 0 {
			r.Impaired++
			r.ConsecutiveImpaired++
			r.WorstStreak = max(r.WorstStreak, r.ConsecutiveImpaired)
		} else {
			r.ConsecutiveImpaired = 0
		}
		for i := len(h.Scans) - 1; i >= 0; i-- {
			sc := h.Scans[i]
			if sc.At < r.Start || sc.At > r.Due {
				continue
			}
			lane := sc.Network + "/" + sc.Lane
			k := lane + strconv.FormatInt(sc.At, 10)
			if seen[k] {
				continue
			}
			seen[k] = true
			r.Recent = append(r.Recent, sc)
			if !sc.Scheduled {
				continue
			}
			if sc.Failed {
				r.Failed[sc.Network+"/"+sc.Code]++
				r.Unresolved[lane]++
			} else if sc.Partial || sc.Actual != sc.Lane {
				r.Partial[lane]++
				r.Unresolved[lane]++
			} else if sc.Batches > 0 {
				r.Successful[lane]++
				if r.Unresolved[lane] > 0 {
					r.Recovered[lane]++
					delete(r.Unresolved, lane)
				}
			}
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	if n := len(r.Recent); n > 24 {
		r.Recent = r.Recent[n-24:]
	}
	if r.Start != 0 {
		if r.Last < r.Due && now-r.Last > 120000 {
			r.State = "stalled"
		}
		if r.Last >= r.Due {
			r.State = "observed"
			if r.MaxGapMs > 120000 || r.WorstStreak > 2 || len(r.Unresolved) > 0 || r.DesktopClosed == 0 || len(r.Failed) > 0 {
				r.State = "needs review"
			}
			for _, lane := range []string{"linkedin/relevant", "linkedin/recent", "x/forYou", "x/following"} {
				if r.Successful[lane] == 0 {
					r.State = "needs review"
				}
			}
		}
	}
	r.Latest = s.health()
	r.History, err = s.store.HistoryCounts()
	return r, err
}

func (s *Server) ops(out http.ResponseWriter, r *http.Request) {
	if s.store == nil || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		http.Error(out, "unauthorized", 401)
		return
	}
	out.Header().Set("Content-Type", "application/json")
	out.Header().Set("X-Content-Type-Options", "nosniff")
	path := r.URL.Path
	if path == "/v1/history/rehearsal" && r.Method == "POST" {
		if !s.drilling.CompareAndSwap(false, true) {
			http.Error(out, "in progress", 409)
			return
		}
		defer s.drilling.Store(false)
		result, e := s.store.RecoveryDrill()
		if e != nil {
			http.Error(out, "recovery check failed", 500)
			return
		}
		json.NewEncoder(out).Encode(result)
		return
	}
	followup := path == "/v1/checks/followup"
	if (path == "/v1/checks" || followup) && (r.Method == "GET" || r.Method == "POST") {
		if r.Method == "POST" && s.recordWindow(true, followup) != nil {
			http.Error(out, "unable to start check", 409)
			return
		}
		v, e := s.windowReport(time.Now().UnixMilli(), followup)
		if e != nil {
			http.Error(out, "report unavailable", 500)
			return
		}
		json.NewEncoder(out).Encode(v)
		return
	}
	if r.Method == "GET" {
		pieces := strings.Split(path, "/")
		if len(pieces) == 5 && pieces[2] == "history" {
			id, e := strconv.ParseInt(pieces[4], 10, 64)
			if e == nil && id > 0 {
				var b json.RawMessage
				switch pieces[3] {
				case "board":
					b, e = s.store.BoardAt(id)
				case "feed":
					b, e = s.store.ArchivedFeed(id)
				}
				if e == nil && json.Valid(b) {
					out.Write(b)
					return
				}
			}
		}
	}
	http.NotFound(out, r)
}
