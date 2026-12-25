package app

import (
	"errors"
	"strings"
	"time"
)

// Unlinked excerpts are kept apart from Board.Items and feedPost. No
// opportunity, publication, profile claim or recommendation can refer
// to one through an invented URL.
type feedPreview struct {
	Owner, Author, Profile, Text string
	Seen                         int64
}

func (b *Board) visiblePreviews(owner string, now time.Time) []feedPreview {
	var rows []feedPreview
	cutoff := now.AddDate(0, 0, -30).UnixMilli()
	for _, v := range b.FeedPreviews {
		if owner != "" && v.Owner == owner && v.Seen >= cutoff {
			rows = append(rows, v)
		}
	}
	return rows
}
func (b *Board) savePreviews(owner string, batch []feedPreview, now time.Time) error {
	invalid := errors.New("Invalid read-only feed excerpt.")
	if !verifiedMemberURL(owner) || len(batch) > 40 {
		return invalid
	}
	var saved []feedPreview
	seen := map[[2]string]bool{}
	add := func(v feedPreview) {
		key := [2]string{v.Profile, v.Text}
		if len(saved) < 400 && !seen[key] {
			seen[key] = true
			saved = append(saved, v)
		}
	}
	for _, v := range batch {
		if v.Owner != "" || v.Seen != 0 || !verifiedMemberURL(v.Profile) || sameProfile(owner, v.Profile) ||
			strings.TrimSpace(v.Text) == "" || strings.TrimSpace(v.Author) == "" || len([]rune(v.Author)) > 240 || len([]rune(v.Text)) > 2000 {
			return invalid
		}
		v.Owner = owner
		v.Seen = now.UnixMilli()
		add(v)
	}
	for _, v := range b.visiblePreviews(owner, now) {
		add(v)
	}
	b.FeedPreviews = saved
	return nil
}
