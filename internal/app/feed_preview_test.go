package app

import (
	"testing"
	"time"
)

func TestUnlinkedExcerpts(t *testing.T) {
	var b Board
	owner, peer := li+"in/owner/", li+"in/peer/"
	now := time.Now()
	v := feedPreview{Profile: peer, Author: "Peer", Text: "Seen on the timeline"}
	if b.savePreviews(owner, []feedPreview{v, v}, now) != nil || len(b.visiblePreviews(owner, now)) != 1 || len(b.Items) != 0 || len(b.People) != 0 || len(b.Cards) != 0 {
		t.Fatal("read-only boundary")
	}
	for _, bad := range []string{"", owner, "https://other.invalid/in/peer/", peer + "?unsafe"} {
		v.Profile = bad
		if b.savePreviews(owner, []feedPreview{v}, now) == nil {
			t.Fatal("accepted", bad)
		}
	}
	if len(b.visiblePreviews(peer, now)) > 0 || len(b.visiblePreviews(owner, now.AddDate(0, 0, 31))) > 0 {
		t.Fatal("wrong owner or age")
	}
}
