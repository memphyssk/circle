// Package liarchive reads a user-selected LinkedIn export. It opens only
// allowlisted CSV members, never extracts files, and never follows export URLs.
// Rows are private. Even posts may have been shared with a limited audience.
package liarchive

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Archive struct {
	Connections []Connection
	Activities  []Activity
	Profile     Profile
	Files       []string
	Skipped     int
	Warnings    []string
}
type Connection struct {
	Name, FirstName, LastName, Profile, Email, Company, Position, Notes, Date string
	At                                                                        int64
}
type Activity struct {
	Kind, ID, Text, URL, Date, From, To, FromProfile, ToProfile, Direction, Conversation, Visibility string
	At                                                                                               int64
	Group                                                                                            bool
}
type Profile struct {
	Name, Headline, Summary, Location, Industry, Email, URL string
	Skills                                                  []string
	Positions                                               []Position
}
type Position struct{ Company, Title, Start, End, Description string }

const (
	MaxArchive     = 2 << 30
	MaxCSV         = 256 << 20
	MaxConnections = 50000
	MaxActivities  = 250000
	maxMembers     = 25000
	maxRecord      = 512 << 10
)

var (
	errType    = errors.New("Choose a LinkedIn data ZIP or a supported export CSV.")
	errSize    = errors.New("Choose an export with up to 256 MB of supported CSV data, 50,000 contacts and 250,000 activities.")
	errArchive = errors.New("Could not read the ZIP archive. Select the original unencrypted LinkedIn export.")
	errRecord  = errors.New("The export contains an unreadable or oversized CSV record.")
)

var filenames = []string{"Connections.csv", "Shares.csv", "Comments.csv", "Reactions.csv", "messages.csv", "Invitations.csv", "Profile.csv", "Positions.csv", "Email Addresses.csv", "Skills.csv"}

func canonical(name string) string {
	if !strings.EqualFold(path.Ext(name), ".csv") {
		return ""
	}
	base := key(strings.TrimSuffix(name, path.Ext(name)))
	for _, f := range filenames {
		if key(strings.TrimSuffix(f, ".csv")) == base {
			return f
		}
	}
	return ""
}

// Read opens one regular file and suppresses paths in error messages.
func Read(filename string) (Archive, error) {
	bad := errors.New("Select a readable LinkedIn ZIP or CSV file on your Mac.")
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() {
		return Archive{}, bad
	}
	f, err := os.Open(filename)
	if err != nil {
		return Archive{}, bad
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || !os.SameFile(info, fi) {
		return Archive{}, bad
	}
	return Parse(filepath.Base(filename), f, fi.Size())
}

// Parse consumes a ZIP or standalone CSV using bounded reads. Archive member
// paths never become filesystem paths. No partial data is returned on failure.
func Parse(name string, r io.ReaderAt, size int64) (Archive, error) {
	if size <= 0 || r == nil {
		return Archive{}, errType
	}
	var a Archive
	switch strings.ToLower(path.Ext(name)) {
	case ".csv":
		if size > MaxCSV {
			return Archive{}, errSize
		}
		if err := a.readCSV(canonical(path.Base(name)), io.NewSectionReader(r, 0, size)); err != nil {
			return Archive{}, err
		}
	case ".zip":
		if size > MaxArchive {
			return Archive{}, errors.New("Choose a LinkedIn archive up to 2 GB.")
		}
		if !directoryOK(r, size) {
			return Archive{}, errArchive
		}
		z, err := zip.NewReader(r, size)
		if err != nil || len(z.File) > maxMembers {
			return Archive{}, errArchive
		}
		remaining := uint64(MaxCSV)
		seen := map[string]bool{}
		for _, f := range z.File {
			p := strings.ReplaceAll(f.Name, "\\", "/")
			if strings.HasPrefix(p, "/") || strings.Contains("/"+p+"/", "/../") || strings.Contains("/"+p+"/", "/__MACOSX/") || strings.HasPrefix(path.Base(p), ".") || !f.Mode().IsRegular() {
				continue
			}
			file := canonical(path.Base(p))
			if file == "" || f.UncompressedSize64 == 0 {
				continue
			}
			if seen[file] {
				return Archive{}, errors.New("Multiple copies of " + file + " were found. Choose a single export.")
			}
			seen[file] = true
			if f.UncompressedSize64 > remaining {
				return Archive{}, errSize
			}
			remaining -= f.UncompressedSize64
			rc, err := f.Open()
			if err != nil {
				return Archive{}, errArchive
			}
			// An extra byte allows archive/zip to validate the length and CRC.
			err = a.readCSV(file, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
			rc.Close()
			if err != nil {
				return Archive{}, err
			}
		}
	default:
		return Archive{}, errType
	}
	if len(a.Files) == 0 {
		return Archive{}, errType
	}
	a.markGroups()
	return a, nil
}

func (a *Archive) warn(msg string) {
	for _, w := range a.Warnings {
		if w == msg {
			return
		}
	}
	a.Warnings = append(a.Warnings, msg)
}

// Bound the ZIP directory before archive/zip allocates member descriptors.
// Ordinary exports of the supported size have a single-disk ZIP directory.
func directoryOK(r io.ReaderAt, size int64) bool {
	const endLen = 22
	tail := make([]byte, min(size, int64(65535+endLen)))
	if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil {
		return false
	}
	for i := len(tail) - endLen; i >= 0; i-- {
		d := tail[i:]
		if binary.LittleEndian.Uint32(d) != 0x06054b50 || int(binary.LittleEndian.Uint16(d[20:]))+endLen != len(d) {
			continue
		}
		count := binary.LittleEndian.Uint16(d[10:])
		n := int64(binary.LittleEndian.Uint32(d[12:]))
		start := int64(binary.LittleEndian.Uint32(d[16:]))
		return count <= maxMembers && n <= 8<<20 && start+n == size-int64(len(d))
	}
	return false
}
