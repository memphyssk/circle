// Package travel compares absolute busy intervals with a destination's local
// meeting hours. No system time-zone change or network request is needed.
package travel

import (
	"errors"
	"strings"
	"time"
)

type Window struct {
	Start, End time.Time
	Zone       string
}
type Interval struct{ Start, End int64 }
type Slot struct {
	Interval
	Kind, Day, Time, Label string
}

func Dates(from, until, zone string) (Window, error) {
	if zone == "" || zone == "Local" || len(zone) > 100 {
		return Window{}, errors.New("Choose the destination’s time zone.")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return Window{}, errors.New("Use a time zone such as Europe/London or America/Los_Angeles.")
	}
	start, e1 := time.ParseInLocation("2006-01-02", from, loc)
	last, e2 := time.ParseInLocation("2006-01-02", until, loc)
	if e1 != nil || e2 != nil || last.Before(start) || !last.Before(start.AddDate(0, 0, 31)) {
		return Window{}, errors.New("Choose one to 31 consecutive days.")
	}
	return Window{start, last.AddDate(0, 0, 1), zone}, nil
}

func (w Window) Event(start, end string) (Interval, error) {
	a, e1 := time.ParseInLocation("2006-01-02T15:04", start, w.Start.Location())
	b, e2 := time.ParseInLocation("2006-01-02T15:04", end, w.Start.Location())
	if e1 != nil || e2 != nil || a.Format("2006-01-02T15:04") != start || b.Format("2006-01-02T15:04") != end || a.Before(w.Start) || b.After(w.End) || !b.After(a) {
		return Interval{}, errors.New("Check that the event starts and ends during the trip, in local time.")
	}
	return Interval{a.UnixMilli(), b.UnixMilli()}, nil
}

func (w Window) Overlaps(i Interval) bool {
	return i.Start < w.End.UnixMilli() && i.End > w.Start.UnixMilli()
}

func (i Interval) Free(busy []Interval) bool {
	const buffer = int64(15 * 60 * 1000)
	for _, other := range busy {
		if i.Start < other.End+buffer && i.End+buffer > other.Start {
			return false
		}
	}
	return true
}

func (w Window) Slots(now time.Time, busy []Interval) []Slot {
	var out []Slot
	first := time.Date(w.Start.Year(), w.Start.Month(), w.Start.Day(), 0, 0, 0, 0, w.Start.Location())
	for day := first; day.Before(w.End); day = day.AddDate(0, 0, 1) {
		for _, option := range []struct {
			kind    string
			minutes int
			times   []int
		}{
			{"Coffee", 30, []int{540, 600, 690, 840, 930, 990}},
			{"Meeting", 60, []int{570, 660, 780, 900, 1020}},
			{"Dinner", 90, []int{1080, 1140, 1200}},
		} {
			for _, m := range option.times {
				from := time.Date(day.Year(), day.Month(), day.Day(), m/60, m%60, 0, 0, day.Location())
				end := from.Add(time.Duration(option.minutes) * time.Minute)
				span := Interval{from.UnixMilli(), end.UnixMilli()}
				if from.Before(w.Start) || from.Before(now.Add(30*time.Minute)) || end.After(w.End) || !span.Free(busy) {
					continue
				}
				label := from.Format("Mon, Jan 2, 2006 at 15:04 MST")
				if name, _ := from.Zone(); name != "UTC" && name != from.Format("UTC-07:00") {
					label += from.Format(" (UTC-07:00)")
				}
				out = append(out, Slot{span, option.kind, day.Format("Mon, Jan 2"), from.Format("15:04") + " – " + end.Format("15:04"), label})
			}
		}
	}
	return out
}

// Calendar exports a local VEVENT. Omitting METHOD, ORGANIZER and ATTENDEE
// keeps this file a private reminder, with no invitation or RSVP semantics.
func Calendar(uid, title, place string, i Interval, now time.Time) string {
	escape := strings.NewReplacer("\\", "\\\\", "\r\n", "\\n", "\n", "\\n", "\r", "\\n", ",", "\\,", ";", "\\;")
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	var out strings.Builder
	for _, line := range []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Circle//Calendar//EN", "BEGIN:VEVENT", "UID:" + escape.Replace(uid) + "@circle.local", "DTSTAMP:" + stamp(now), "DTSTART:" + stamp(time.UnixMilli(i.Start)), "DTEND:" + stamp(time.UnixMilli(i.End)), "SUMMARY:" + escape.Replace(title), "LOCATION:" + escape.Replace(place), "END:VEVENT", "END:VCALENDAR"} {
		// Fold at 75 octets without splitting a UTF-8 rune.
		first := 0
		limit := 75
		for n, r := range line {
			if n-first+len(string(r)) > limit {
				out.WriteString(line[first:n])
				out.WriteString("\r\n ")
				first = n
				limit = 74
			}
		}
		out.WriteString(line[first:])
		out.WriteString("\r\n")
	}
	return out.String()
}
