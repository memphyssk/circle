package calendar

import (
	"testing"
	"time"
)

func TestArrivalZonePreservedAcrossCalendarSources(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	g := googleEvent{ID: "flight", Summary: "Flight to Tokyo", Start: stamp{DateTime: "2026-01-01T22:00:00-08:00", TimeZone: "America/Los_Angeles"}, End: stamp{DateTime: "2026-01-03T02:00:00+09:00", TimeZone: "Asia/Tokyo"}, Transparency: "transparent"}
	event, ok := g.project(now, "me@example.test")
	if !ok || !event.Free || event.Clock(false, time.UTC).String() != "America/Los_Angeles" || event.Clock(true, time.UTC).String() != "Asia/Tokyo" {
		t.Fatal(event)
	}
	g.End.TimeZone = ""
	fixed, ok := g.project(now, "me@example.test")
	if !ok || fixed.Clock(true, time.UTC).String() != "UTC+09:00" || time.UnixMilli(fixed.End).In(fixed.Clock(true, time.UTC)).Day() != 3 {
		t.Fatal(fixed)
	}
	g.End.TimeZone = "invalid/unknown"
	fallback, ok := g.project(now, "me@example.test")
	if !ok || fallback.Clock(true, time.UTC).String() != "UTC+09:00" {
		t.Fatal(fallback)
	}
	input := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:abc\nSUMMARY:Flight to Tokyo\nDTSTART;TZID=America/Los_Angeles:20260101T220000\nDTEND;TZID=Asia/Tokyo:20260103T020000\nTRANSP:TRANSPARENT\nEND:VEVENT\nEND:VCALENDAR"
	file, err := Import(input, "me@example.test", now)
	if err != nil || len(file.Events) != 1 {
		t.Fatal(file, err)
	}
	e := file.Events[0]
	if !e.Free || e.Start != event.Start || e.End != event.End || e.StartZone != event.StartZone || e.EndZone != event.EndZone {
		t.Fatal(e)
	}
}

func TestExplicitCancellationsEliminateStaleCopies(t *testing.T) {
	for _, value := range []string{"STATUS:CANCELLED", "ATTENDEE;PARTSTAT=DECLINED:MAILTO:me@example.test"} {
		input := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:abc\nSUMMARY:Trip to Barcelona\nDTSTART:20261217T090000Z\nEND:VEVENT\nBEGIN:VEVENT\nUID:abc\n" + value + "\nEND:VEVENT\nEND:VCALENDAR"
		file, err := Import(input, "me@example.test", testDay)
		if err != nil || len(file.Events) != 0 || !file.Canceled[eventID("File", "abc\x00")] {
			t.Fatal(file, err)
		}
	}
}
