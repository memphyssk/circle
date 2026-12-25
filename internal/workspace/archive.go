package workspace

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/local/circle/internal/liarchive"
)

// Parse on the Mac. Never pass a local path to a service file reader or
// upload arbitrary zip members. The staged rows share a desktop lifetime.
type archivePart struct {
	ID   string
	Name string
	Data liarchive.Archive
}
type archiveUpload struct {
	part  archivePart
	bytes int
}

func (u *archiveUpload) append(b json.RawMessage) bool {
	var p archivePart
	if json.Unmarshal(b, &p) != nil || p.ID == "" || len(p.ID) > 100 || len(b) > 7<<20 {
		return false
	}
	if p.Name != "" {
		if u.part.ID != "" || filepath.Base(p.Name) != p.Name || len(p.Name) > 255 || strings.ContainsAny(p.Name, "/\\\x00") || len(p.Data.Activities)+len(p.Data.Connections) != 0 {
			return false
		}
		u.part = p
		u.bytes = len(b)
		return true
	}
	if p.ID != u.part.ID || u.bytes+len(b) > 2*liarchive.MaxCSV ||
		len(u.part.Data.Activities)+len(p.Data.Activities) > liarchive.MaxActivities ||
		len(u.part.Data.Connections)+len(p.Data.Connections) > liarchive.MaxConnections {
		return false
	}
	u.bytes += len(b)
	u.part.Data.Activities = append(u.part.Data.Activities, p.Data.Activities...)
	u.part.Data.Connections = append(u.part.Data.Connections, p.Data.Connections...)
	return true
}
func transmitArchive(w *wire, id, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("Choose a LinkedIn file on this Mac.")
	}
	data, err := liarchive.Read(path)
	if err != nil {
		return err
	}
	c, a := data.Connections, data.Activities
	data.Connections = nil
	data.Activities = nil
	send := func(p archivePart) error {
		body, err := json.Marshal(p)
		if err != nil || len(body) > 7<<20 {
			return errors.New("Archive record exceeds the transfer limit.")
		}
		return w.send("archive", json.RawMessage(body))
	}
	if err = send(archivePart{id, filepath.Base(path), data}); err != nil {
		return err
	}
	for len(c)+len(a) > 0 {
		var rows liarchive.Archive
		if len(c) > 0 {
			n := min(128, len(c))
			rows.Connections, c = c[:n], c[n:]
		} else {
			n := min(128, len(a))
			rows.Activities, a = a[:n], a[n:]
		}
		if err = send(archivePart{ID: id, Data: rows}); err != nil {
			return err
		}
	}
	return nil
}
