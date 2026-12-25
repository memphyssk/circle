package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Checks are independent of the live-board snapshot. No caller-supplied
// timestamps or reset operation are exposed over HTTP.
const TrialDuration = 72 * time.Hour

func (s *Store) RecordCheck(at int64, start bool, data json.RawMessage) error {
	return s.recordWindow(at, start, false, data)
}

// A follow-up can overlap the original run. Starting it again while it is
// active must never reset either window or discard any observations.
func (s *Store) StartFollowup(at int64, data json.RawMessage) error {
	return s.recordWindow(at, true, true, data)
}
func (s *Store) FollowupStart() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return 0, os.ErrClosed
	}
	var at int64
	err := s.db.QueryRow("SELECT COALESCE(max(at),0) FROM check_windows").Scan(&at)
	return at, err
}

func (s *Store) recordWindow(at int64, start, followup bool, data json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return os.ErrClosed
	}
	var first, last, latest int64
	if err := s.db.QueryRow("SELECT COALESCE((SELECT min(at) FROM checks),0),COALESCE((SELECT max(at) FROM checks),0),COALESCE((SELECT max(at) FROM check_windows),0)").Scan(&first, &last, &latest); err != nil {
		return err
	}
	duration := TrialDuration.Milliseconds()
	if followup {
		if first == 0 {
			return fmt.Errorf("start the initial run first")
		}
		if latest > 0 && last < latest+duration {
			return nil
		}
		if at <= last {
			return fmt.Errorf("a later sample is required")
		}
	} else if first == 0 && !start || first != 0 && (start || last >= max(first, latest)+duration ||
		at-last < 60000 && !(last < first+duration && at >= first+duration) && !(latest > 0 && last < latest+duration && at >= latest+duration)) {
		return nil
	}
	if at <= 0 || !json.Valid(data) {
		return fmt.Errorf("invalid check")
	}
	body, err := s.seal(data, []byte(fmt.Sprintf("Circle/check/v1/%d", at)))
	if err != nil {
		return err
	}
	if followup {
		tx, e := s.db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if _, e = tx.Exec("INSERT INTO checks VALUES(?,?)", at, body); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO check_windows VALUES(?)", at); e != nil {
			return e
		}
		return tx.Commit()
	}
	_, err = s.db.Exec("INSERT INTO checks VALUES(?,?)", at, body)
	return err
}
func (s *Store) ReadChecks(visit func(int64, json.RawMessage) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.history == nil {
		return os.ErrClosed
	}
	rows, err := s.db.Query("SELECT at,body FROM checks ORDER BY at")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		var enc []byte
		if err = rows.Scan(&at, &enc); err != nil {
			return err
		}
		data, e := s.openRecord(enc, fmt.Sprintf("Circle/check/v1/%d", at))
		if e != nil {
			return e
		}
		if err = visit(at, data); err != nil {
			return err
		}
	}
	return rows.Err()
}
