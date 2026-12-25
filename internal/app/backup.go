package app

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"
)

// The entire config, including recovery material, lives in the locally sealed
// state. No key or write token is projected into the UI, analytics or backup.
type backupConfig struct {
	Detached               string // One-way binding for reconnecting the same encrypted archive.
	URL, Secret, Key       string
	Head, Pending, Content string
	Updated                int64
	Bytes                  int
	Paused, Conflict       bool
}
type backupRuntime struct {
	transport http.RoundTripper
	cancel    context.CancelFunc
	message   string
	next      time.Time
	revision  uint64
	restoring bool
}

func (a *Engine) backupView() Object {
	cfg, b := a.st.Backup, a.backup
	return Object{"URL": cfg.URL, "Enabled": cfg.URL != "", "Paused": cfg.Paused, "Conflict": cfg.Conflict,
		"Last": cfg.Updated, "Size": cfg.Bytes, "Busy": b.cancel != nil || b.restoring, "Message": b.message,
		"Diagnostics": a.st.Reporting.valid() && a.st.Reporting.URL == cfg.URL}
}
func (a *Engine) commitBackup(cfg backupConfig, report reportDestination) error {
	old, prev := a.st.Backup, a.st.Reporting
	a.st.Backup, a.st.Reporting = cfg, report
	if err := a.db.Save(&a.st); err != nil {
		a.st.Backup, a.st.Reporting = old, prev
		return errors.New("Could not save your backup settings on this Mac.")
	}
	a.syncReports()
	return nil
}
func (a *Engine) scheduleBackup() {
	cfg, b := a.st.Backup, &a.backup
	if !a.st.Live || cfg.URL == "" || cfg.Paused || cfg.Conflict || b.cancel != nil || b.restoring || a.now().Before(b.next) {
		return
	}
	db, ok := a.db.(backupStorage)
	if !ok || db.Revision() == b.revision && cfg.Pending == "" && cfg.Head != "" {
		return
	}
	if b.next.IsZero() && cfg.Pending == "" && cfg.Updated > 0 {
		due := time.UnixMilli(cfg.Updated).Add(15 * time.Minute)
		if a.now().Before(due) && due.Sub(a.now()) <= 15*time.Minute {
			b.next = due
			return
		}
	}
	a.startBackup(db)
}
func (a *Engine) startBackup(db backupStorage) {
	cfg := a.st.Backup
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	a.backup.cancel = cancel
	a.backup.message = "Preparing an encrypted copy…"
	a.trace("cloud", "Backup", "", "Prepare encrypted backup", "start", "")
	a.emit("changed", nil)
	client := cloudClient{cfg.URL, cfg.Secret, a.backup.transport}
	go func() {
		defer cancel()
		revision, err := a.pushBackup(ctx, db, client, cfg)
		a.mu.Lock()
		defer a.mu.Unlock()
		b := &a.backup
		b.cancel = nil
		if err != nil {
			a.trace("cloud", "Backup", "", "Backup interrupted", "failed", "Check Settings → Cloud")
			b.message = err.Error()
			b.next = a.now().Add(2 * time.Minute)
			if errors.Is(err, errBackupConflict) {
				c := a.st.Backup
				c.Conflict = true
				if a.commitBackup(c, a.st.Reporting) != nil {
					b.next = a.now().Add(time.Hour)
				}
			}
		} else {
			a.trace("cloud", "Backup", "", "Backup complete", "done", "")
			b.message = ""
			b.revision = revision
			b.next = a.now().Add(15 * time.Minute)
		}
		a.emit("changed", nil)
	}()
}
func (a *Engine) pushBackup(ctx context.Context, db backupStorage, c cloudClient, cfg backupConfig) (uint64, error) {
	if !c.valid() || !backupHash.MatchString(cfg.Key) {
		return 0, errBackupResponse
	}
	// A previous upload might have committed just before losing its reply.
	// Adopt only the exact ciphertext hash persisted on this Mac before PUT.
	if cfg.Pending != "" {
		versions, err := c.list(ctx)
		if err != nil {
			return 0, err
		}
		head := ""
		if len(versions) > 0 {
			head = versions[0].ID
		}
		if head == cfg.Pending {
			cfg.Head = head
			cfg.Pending = ""
			cfg.Updated = versions[0].Created
			cfg.Bytes = versions[0].Size
			cfg.Content = ""
		} else if head != cfg.Head {
			return 0, errBackupConflict
		}
	}
	data, hash, rev, err := encodeBackup(ctx, db, cfg.Key)
	if err != nil {
		return 0, err
	}
	if cfg.Content == hash && cfg.Head != "" && cfg.Pending == "" {
		// Check that the retained copy still exists after a restart.
		versions, err := c.list(ctx)
		if err != nil {
			return 0, err
		}
		if len(versions) == 0 || versions[0].ID != cfg.Head {
			return 0, errBackupConflict
		}
		return rev, nil
	}
	cfg.Pending = digest(data)
	a.mu.Lock()
	if ctx.Err() != nil {
		a.mu.Unlock()
		return 0, errBackupOffline
	}
	unchanged := rev == db.Revision()
	err = a.commitBackup(cfg, a.st.Reporting)
	if unchanged {
		rev = db.Revision()
	}
	a.backup.message = "Uploading encrypted workspace…"
	a.emit("changed", nil)
	a.mu.Unlock()
	if err != nil {
		return 0, err
	}
	version, err := c.put(ctx, data, cfg.Head)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg.Head = version.ID
	cfg.Pending = ""
	cfg.Content = hash
	cfg.Updated = version.Created
	cfg.Bytes = version.Size
	unchanged = unchanged && rev == db.Revision()
	err = a.commitBackup(cfg, a.st.Reporting)
	if unchanged {
		rev = db.Revision()
	}
	return rev, err
}

func (a *Engine) freshForRestore() bool {
	if !a.st.Live || a.st.Backup.URL != "" || a.feed.loading || a.feed.blocked || len(a.feed.posts) > 0 || len(a.busy) > 0 || a.active != "" || a.Phone != nil || a.st.Telegram.Owner != 0 || a.telegram.pending != nil || a.telegram.connecting {
		return false
	}
	// A first 'state' call rolls the date forward, initializing empty maps.
	// Accept exactly the default workspace, before any personal data is added.
	if !reflect.DeepEqual(a.st.Settings, Config{Posts: 1, MonitorMinutes: 120}) {
		return false
	}
	b := a.st.Real
	b.topicIndex = nil
	for key := range b.Last {
		if key != "day" {
			return false
		}
	}
	b.Last = nil
	if len(b.Cards) == 0 {
		b.Cards = nil
	}
	empty := Board{}
	empty.initializeReview()
	if reflect.DeepEqual(b, empty) {
		return true
	}
	empty.recordChanges(a.now())
	empty.Last = nil
	if len(empty.Cards) == 0 {
		empty.Cards = nil
	}
	return reflect.DeepEqual(b, empty)
}
func (a *Engine) backupCommand(method string, p Params) (any, error) {
	if p.phone != nil || !a.st.Live {
		return nil, ErrStale
	}
	db, ok := a.db.(backupStorage)
	if !ok {
		return nil, errors.New("Backups require Circle’s encrypted Mac database.")
	}
	cfg, b := a.st.Backup, &a.backup
	if b.cancel != nil || b.restoring {
		return nil, errors.New("A backup or restore is still in progress.")
	}
	switch method {
	case "backupKey":
		if cfg.URL != "" {
			return nil, ErrStale
		}
		return id() + id(), nil
	case "backupNow":
		if cfg.URL == "" || cfg.Conflict {
			return nil, ErrStale
		}
		a.startBackup(db)
		return true, nil
	case "backupPause", "backupDisconnect":
		if cfg.URL == "" {
			return nil, ErrStale
		}
		report := a.st.Reporting
		if method == "backupPause" {
			cfg.Paused = p.Enabled
		} else {
			if report.URL == cfg.URL {
				report = reportDestination{}
			}
			cfg = backupConfig{Detached: digest([]byte(cfg.URL + "\x00" + cfg.Key)), Head: cfg.Head, Pending: cfg.Pending}
		}
		if err := a.commitBackup(cfg, report); err != nil {
			return nil, err
		}
		*b = backupRuntime{transport: b.transport}
		a.emit("changed", nil)
		return true, nil
	case "backupList", "backupConnect", "backupRestore":
	default:
		return nil, ErrStale
	}
	if cfg.URL != "" {
		return nil, ErrStale
	}
	c := cloudClient{strings.ToLower(strings.TrimSuffix(strings.TrimSpace(p.URL), "/")), strings.TrimSpace(p.Secret), b.transport}
	if !c.valid() {
		return nil, errors.New("Enter your Circle Cloud HTTPS .up.railway.app address and dedicated backup token.")
	}
	resume := cfg.Detached != "" && cfg.Detached == digest([]byte(c.origin+"\x00"+p.Key))
	if method == "backupList" {
		a.mu.Unlock()
		versions, err := c.list(context.Background())
		a.mu.Lock()
		if err != nil {
			return nil, err
		}
		if cfg != a.st.Backup {
			return nil, ErrStale
		}
		if resume && len(versions) > 0 && versions[0].ID != cfg.Head && versions[0].ID != cfg.Pending {
			return nil, errBackupConflict
		}
		return Object{"Versions": versions, "Fresh": a.freshForRestore(), "Resume": resume && len(versions) > 0}, nil
	}
	if !backupHash.MatchString(p.Key) || p.Key == c.token || p.Key == p.Data {
		return nil, errors.New("Choose the matching recovery file.")
	}
	report := a.st.Reporting
	if p.Data != "" {
		report = reportDestination{URL: c.origin, Secret: strings.TrimSpace(p.Data)}
		if !report.valid() || report.Secret == c.token {
			return nil, errors.New("Use a separate diagnostics token.")
		}
	}
	cfg = backupConfig{URL: c.origin, Secret: c.token, Key: p.Key}
	if method == "backupConnect" {
		if resume && p.ID != "" {
			if p.ID != a.st.Backup.Head && p.ID != a.st.Backup.Pending {
				return nil, ErrStale
			}
			cfg.Head = p.ID
		}
		if err := a.commitBackup(cfg, report); err != nil {
			return nil, err
		}
		a.startBackup(db)
		return true, nil
	}
	if !a.freshForRestore() || !backupHash.MatchString(p.ID) {
		return nil, errors.New("Restore on a fresh Circle workspace before adding any accounts or data.")
	}
	rev := db.Revision()
	b.restoring = true
	a.mu.Unlock()
	versions, err := c.list(context.Background())
	var chosen backupVersion
	var raw []byte
	if err == nil {
		for _, v := range versions {
			if v.ID == p.ID {
				chosen = v
				break
			}
		}
		raw, err = c.fetch(context.Background(), chosen)
	}
	a.mu.Lock()
	b.restoring = false
	if err != nil {
		return nil, err
	}
	if !a.freshForRestore() || db.Revision() != rev {
		return nil, errors.New("The workspace changed. Recovery stopped.")
	}
	cfg.Head = versions[0].ID
	cfg.Updated = chosen.Created
	cfg.Bytes = chosen.Size
	// Never promote an older version to the current head in the background.
	cfg.Paused = chosen.ID != cfg.Head
	restored := State{Version: 1, Live: true, Demo: a.st.Demo, Reporting: report, Backup: cfg}
	if err := recoverBackup(db, rev, &restored, p.Key, raw); err != nil {
		return nil, err
	}
	a.st = restored
	a.liveLog.clear()
	b.revision = db.Revision()
	b.next = a.now().Add(15 * time.Minute)
	a.loadFeed()
	a.changed()
	return true, nil
}
