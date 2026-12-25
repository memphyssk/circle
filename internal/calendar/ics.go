package calendar

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var errFile = errors.New("Choose a UTF-8 .ics calendar up to 512 KB with individual or expanded events.")

// Folded property lines and quoted parameters are common in Calendar exports.
// Values are projected from VEVENT only. No URI from an import is opened.
func parts(line string, sep byte) []string {
	var out []string
	quoted := false
	start := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case sep:
			if !quoted {
				out = append(out, line[start:i])
				start = i + 1
				if sep == ':' {
					return append(out, line[start:])
				}
			}
		}
	}
	return append(out, line[start:])
}
func icalStamp(value, zone string, loc *time.Location) (time.Time, error) {
	if strings.HasSuffix(value, "Z") {
		return time.Parse("20060102T150405Z", value)
	}
	if zone != "" {
		var err error
		loc, err = time.LoadLocation(zone)
		if err != nil {
			return time.Time{}, errFile
		}
	}
	if len(value) == 8 {
		return time.ParseInLocation("20060102", value, loc)
	}
	return time.ParseInLocation("20060102T150405", value, loc)
}

type item struct {
	title, uid, instance, location                string
	start, end                                    time.Time
	allDay, omit, declined, large, free, canceled bool
	guests                                        []Guest
}

func (v item) event(now time.Time) (Event, bool) {
	if v.uid == "" || v.omit || v.declined || v.canceled || v.start.IsZero() {
		return Event{}, false
	}
	if v.end.IsZero() {
		if v.allDay {
			v.end = v.start.AddDate(0, 0, 1)
		} else {
			v.end = v.start
		}
	}
	if !inWindow(v.start, v.end, now) || v.end.Before(v.start) {
		return Event{}, false
	}
	if v.title == "" {
		v.title = "Busy"
	}
	if v.large {
		v.guests = nil
	}
	event := Event{Source: "File", ID: eventID("File", v.uid+"\x00"+v.instance), Title: v.title, Location: v.location, Start: v.start.UnixMilli(), End: v.end.UnixMilli(), AllDay: v.allDay, Guests: v.guests, Free: v.free}
	if !v.allDay {
		event.StartZone = clockZone(v.start, v.start.Location().String())
		event.EndZone = clockZone(v.end, v.end.Location().String())
	}
	return event, true
}

var unescape = strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)

func (v *item) property(line, account string, loc *time.Location) {
	data := parts(line, ':')
	if len(data) != 2 {
		return
	}
	key := parts(data[0], ';')
	params := map[string]string{}
	for _, s := range key[1:] {
		k, val, ok := strings.Cut(s, "=")
		if ok {
			params[strings.ToUpper(k)] = strings.Trim(val, "\"")
		}
	}
	value := strings.TrimSpace(data[1])
	switch strings.ToUpper(key[0]) {
	case "UID":
		v.uid = value
	case "RECURRENCE-ID":
		v.instance = value
	case "RRULE", "RDATE", "EXRULE", "EXDATE":
		v.omit = true
	case "LOCATION":
		v.location = tidy(unescape.Replace(value), 200)
	case "SUMMARY":
		v.title = tidy(unescape.Replace(value), 160)
	case "STATUS":
		v.canceled = strings.EqualFold(value, "CANCELLED")
	case "TRANSP":
		v.free = strings.EqualFold(value, "TRANSPARENT")
	case "DTSTART", "DTEND":
		stamp, e := icalStamp(value, params["TZID"], loc)
		if e != nil {
			v.omit = true
			return
		}
		if strings.EqualFold(key[0], "DTSTART") {
			v.start = stamp
			v.allDay = len(value) == 8
		} else {
			v.end = stamp
		}
	case "ATTENDEE":
		if strings.ContainsAny(value, "\r\n\x00") || !strings.HasPrefix(strings.ToLower(value), "mailto:") {
			return
		}
		addr := strings.ToLower(value[7:])
		if !validEmail(addr) {
			return
		}
		declined := strings.EqualFold(params["PARTSTAT"], "DECLINED")
		if strings.EqualFold(account, addr) {
			v.declined = declined
			return
		}
		if declined || strings.EqualFold(params["CUTYPE"], "RESOURCE") || strings.EqualFold(params["CUTYPE"], "ROOM") {
			return
		}
		for _, g := range v.guests {
			if g.Email == addr {
				return
			}
		}
		if len(v.guests) >= 25 {
			v.large = true
			return
		}
		v.guests = append(v.guests, Guest{Email: addr, Name: tidy(params["CN"], 100)})
	}
}

// Import replaces the file snapshot only when an unambiguous event is found.
// Keep a separate endpoint for clearing an old snapshot and its drafts.
func Import(raw, account string, now time.Time) (Result, error) {
	if len(raw) > 512*1024 || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return Result{}, errFile
	}
	raw = strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	raw = strings.NewReplacer("\n ", "", "\n\t", "").Replace(raw)
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) < 3 || !strings.EqualFold(lines[0], "BEGIN:VCALENDAR") || !strings.EqualFold(lines[len(lines)-1], "END:VCALENDAR") {
		return Result{}, errFile
	}
	var v *item
	result := Result{Canceled: make(map[string]bool)}
	cancel := false
	seen := map[string]bool{}
	var stack []string
	for _, line := range lines[1 : len(lines)-1] {
		if len(line) > 128*1024 {
			return Result{}, errFile
		}
		key, value, _ := strings.Cut(line, ":")
		switch strings.ToUpper(key) {
		case "BEGIN":
			if len(stack) == 0 && strings.EqualFold(value, "VEVENT") {
				v = &item{canceled: cancel}
			}
			stack = append(stack, strings.ToUpper(value))
			if len(stack) > 8 {
				return Result{}, errFile
			}
		case "END":
			n := len(stack)
			if n == 0 || !strings.EqualFold(stack[n-1], value) {
				return Result{}, errFile
			}
			stack = stack[:n-1]
			if n == 1 && v != nil {
				if (v.canceled || v.declined || cancel) && v.uid != "" {
					result.Canceled[eventID("File", v.uid+"\x00"+v.instance)] = true
				}
				e, ok := v.event(now)
				v = nil
				if !ok || seen[e.ID] {
					result.Skipped++
					continue
				}
				seen[e.ID] = true
				if len(result.Events) >= 400 {
					result.More = true
					continue
				}
				result.Events = append(result.Events, e)
			}
		default:
			if len(stack) == 0 && strings.EqualFold(key, "METHOD") && strings.EqualFold(value, "CANCEL") {
				cancel = true
			}
			if v != nil && len(stack) == 1 {
				v.property(line, account, now.Location())
			}
		}
	}
	if len(stack) > 0 {
		return Result{}, errFile
	}
	if len(result.Canceled) > 0 {
		keep := result.Events[:0]
		for _, e := range result.Events {
			if !result.Canceled[e.ID] {
				keep = append(keep, e)
			}
		}
		result.Events = keep
	}
	if len(result.Events) == 0 && len(result.Canceled) == 0 {
		return Result{}, errors.New("No eligible events in the current window. Export individual events from the past 7 days or the next 14 days. Recurrence rules need expansion.")
	}
	sortEvents(result.Events)
	return result, nil
}
