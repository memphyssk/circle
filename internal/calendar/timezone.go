package calendar

import "time"

// Preserve the clock in the entry. A flight can depart and arrive in
// different zones. An RFC 3339 offset alone cannot identify a city.
func clockZone(t time.Time, name string) string {
	if name != "" && name != "Local" && len(name) <= 100 {
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	return t.Format("Z07:00")
}

// Clock uses the event's own time zone when present. Older snapshots have
// only absolute timestamps, so use the same local clock as the meeting list.
func (e Event) Clock(arrival bool, fallback *time.Location) *time.Location {
	zone := e.StartZone
	if arrival && e.EndZone != "" {
		zone = e.EndZone
	}
	if zone == "" {
		return fallback
	}
	if zone == "Z" {
		return time.UTC
	}
	if t, err := time.Parse("-07:00", zone); err == nil {
		_, offset := t.Zone()
		return time.FixedZone("UTC"+zone, offset)
	}
	if loc, err := time.LoadLocation(zone); err == nil {
		return loc
	}
	return fallback
}
