package travel

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSlotsUseDestinationTimeAndBufferAcrossDST(t *testing.T) {
	w, err := Dates("2026-03-07", "2026-03-09", "America/New_York")
	if err != nil || w.End.Sub(w.Start) != 71*time.Hour {
		t.Fatal(w, err)
	}
	if _, err := w.Event("2026-03-08T02:30", "2026-03-08T03:30"); err == nil {
		t.Fatal("normalized nonexistent wall time")
	}
	interval, err := w.Event("2026-03-07T09:30", "2026-03-07T09:45")
	if err != nil {
		t.Fatal(err)
	}
	rows := w.Slots(w.Start, []Interval{interval})
	var before, after bool
	for _, s := range rows {
		start := time.UnixMilli(s.Start).In(w.Start.Location())
		if start.Day() == 7 && start.Hour() == 9 {
			t.Fatal("ignored buffer")
		}
		if start.Day() == 7 && start.Hour() == 10 && start.UTC().Hour() == 15 {
			before = true
		}
		if start.Day() == 8 && start.Hour() == 10 && start.UTC().Hour() == 14 {
			after = true
		}
	}
	if !before || !after {
		t.Fatal("slots lost at DST change")
	}
}
func TestDatesRequireValidWindow(t *testing.T) {
	for _, p := range [][3]string{{"2026-01-01", "2026-01-02", "Bogus/TZ"}, {"2026-01-03", "2026-01-02", "UTC"}, {"2026-01-01", "2026-02-01", "UTC"}} {
		if _, err := Dates(p[0], p[1], p[2]); err == nil {
			t.Fatal("invalid window accepted")
		}
	}
}
func TestCalendarPrivateEscapingAndFolding(t *testing.T) {
	data := Calendar("uid", strings.Repeat("東京", 90)+"\nATTENDEE:mailto:bad@example.org", "Café, A;B", Interval{1000, 2000}, time.Unix(0, 0))
	if strings.Contains(data, "\r\nATTENDEE:") || strings.Contains(data, "METHOD:") || !strings.Contains(data, "LOCATION:Café\\, A\\;B") || !strings.Contains(data, "DTSTART:19700101T000001Z") {
		t.Fatal(data)
	}
	for _, line := range strings.Split(data, "\r\n") {
		if len(line) > 75 || !utf8.ValidString(line) {
			t.Fatal(line)
		}
	}
}

func TestArrivalAndPartialLastDay(t *testing.T) {
	zone := time.FixedZone("UTC+09:00", 9*3600)
	start := time.Date(2026, 1, 1, 17, 30, 0, 0, zone)
	w := Window{Start: start, End: start.Add(17 * time.Hour)}
	slots := w.Slots(start.Add(-time.Hour), nil)
	days := map[int]bool{}
	for _, slot := range slots {
		if slot.Start < start.UnixMilli() || slot.End > w.End.UnixMilli() || strings.Count(slot.Label, "UTC+09:00") != 1 {
			t.Fatal("invalid slot", slot)
		}
		days[time.UnixMilli(slot.Start).In(zone).Day()] = true
	}
	if len(days) != 2 {
		t.Fatal("lost partial day", slots)
	}
}
