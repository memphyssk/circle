package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/local/circle/internal/calendar"
	"github.com/local/circle/internal/gmail"
	"github.com/local/circle/internal/travel"
)

type tripParams struct {
	ID, Place, PersonID, Kind, Channel, Name, Destination, Reply string
	Start                                                        int64
}

// The current calendar snapshot is the only source of locations and dates.
// Persist delivery history but never persist a derived visit as an itinerary.
type tripPlan struct {
	ID, City, Zone string
	event          calendar.Event
	window         travel.Window
}
type tripBinding struct {
	travel.Interval
	ID, PersonID, Name, Kind, Place, City, Zone, Label string
}
type tripInvite struct {
	tripBinding
	CardID, Status, Reply, Destination, Channel string
}
type TripLog struct {
	Invites []tripInvite
	// Preserve data from older workspaces on disk, without loading it as
	// evidence or sending it to the UI, planner or invitation code.
	LegacyPlans  json.RawMessage `json:"Plans,omitempty"`
	LegacyCities json.RawMessage `json:"Cities,omitempty"`
	LegacyActive string          `json:"Active,omitempty"`
}
type tripContact struct {
	ID, Name, Why, Email, Profile, OfferID string
	Star                                   bool
}
type tripDay struct {
	Plan    tripPlan
	Matches []tripContact
	Slots   []travel.Slot
	Invites []tripInvite
}

var (
	travelTitle    = regexp.MustCompile(`(?i)^(?:(?:business |work )?trip to|travel to|visit to|conference in|summit in|hotel in|stay in|(?:flight|train)(?: from .+?)? to)\s+(.+)`)
	travelLocation = regexp.MustCompile(`(?i)^(?:(?:business |work )?trip|travel|visit|hotel(?: reservation)?|conference|summit)$`)
	travelLabel    = regexp.MustCompile(`(?i)^(?:(?:business |work )?trip|visit|travel)\s*[:–—-]\s*(.+)$`)
	travelSuffix   = regexp.MustCompile(`(?i)^(.+?)\s+(?:business |work )?trip$`)
	virtual        = regexp.MustCompile(`(?i)\b(?:online|remote|virtual|zoom|hangouts|teams|webinar|webex|skype|google meet|meet\.google|https?|tbd|cancelled|canceled)\b`)
	cityName       = regexp.MustCompile(`^[\pL][\pL\pM.'’ -]{1,84}$`)
)

// A room, an address on a regular appointment, and a feed post mentioning a
// place are not itineraries. Require a recognizable calendar travel marker.
func destination(e calendar.Event) (string, bool) {
	var candidate string
	if m := travelTitle.FindStringSubmatch(e.Title); m != nil {
		candidate = m[1]
	} else if travelLocation.MatchString(e.Title) {
		candidate = e.Location
	} else if m := travelLabel.FindStringSubmatch(e.Title); m != nil {
		candidate = m[1]
	} else if m := travelSuffix.FindStringSubmatch(e.Title); m != nil {
		candidate = m[1]
	} else {
		return "", false
	}
	if virtual.MatchString(e.Title + " " + e.Location) {
		return "", false
	}
	for _, sep := range []string{",", " (", " - ", " – ", " — ", " | ", " · "} {
		candidate, _, _ = strings.Cut(candidate, sep)
	}
	candidate = strings.TrimSpace(candidate)
	if !cityName.MatchString(candidate) || len(strings.Fields(candidate)) > 5 {
		return "", false
	}
	parts := tripWords(candidate)
	for _, word := range []string{"room", "hotel", "airport", "office", "terminal", "street", "avenue", "hall", "center", "centre", "home", "with", "for", "via", "to", "and", "planning", "team", "family", "road", "day", "work", "business", "holiday", "annual", "upcoming", "next", "school", "company", "summer", "winter", "fall", "spring"} {
		if strings.Contains(parts, " "+word+" ") {
			return "", false
		}
	}
	title := strings.ToLower(e.Title)
	return candidate, strings.HasPrefix(title, "flight") || strings.HasPrefix(title, "train")
}

func (g AgendaLog) visit(e calendar.Event, now time.Time) (tripPlan, bool) {
	city, arrival := destination(e)
	if city == "" || e.ID == "" || e.End < e.Start || e.Source != "Google" && e.Source != "File" && e.Source != "Demo" {
		return tripPlan{}, false
	}
	loc := e.Clock(arrival, now.Location())
	from := time.UnixMilli(e.Start).In(loc)
	till := time.UnixMilli(max(e.Start, e.End-1)).In(loc)
	if arrival && !e.AllDay {
		from = time.UnixMilli(e.End).In(loc)
		till = from
	}
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, loc)
	end := time.Date(till.Year(), till.Month(), till.Day()+1, 0, 0, 0, 0, loc)
	if arrival && !e.AllDay {
		start = from
	}
	if start.Before(now) {
		start = now.In(loc)
	}
	// Avoid suggesting times beyond the fetched calendar window.
	synced := g.Synced
	if e.Source == "File" {
		synced = g.Imported
	}
	horizon := now.AddDate(0, 0, 14)
	if synced > 0 {
		covered := time.UnixMilli(synced).In(now.Location()).AddDate(0, 0, 14)
		if covered.Before(horizon) {
			horizon = covered
		}
	}
	if end.After(horizon) {
		end = horizon
	}
	if !end.After(now) || !start.Before(end) {
		return tripPlan{}, false
	}
	return tripPlan{ID: relKey("calendar-visit", eventRevision(e)), City: city, Zone: loc.String(), event: e, window: travel.Window{Start: start, End: end, Zone: loc.String()}}, true
}

func (g AgendaLog) findVisit(id string, now time.Time) (tripPlan, bool) {
	for _, e := range g.events(now) {
		if p, ok := g.visit(e, now); ok && p.ID == id {
			return p, true
		}
	}
	return tripPlan{}, false
}
func tripField(v string, n int) bool {
	return v != "" && v == strings.TrimSpace(v) && clip(v, n) == v && strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) < 0
}
func tripWords(s string) string {
	return " " + strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")) + " "
}
func tripLocal(text, city string) bool {
	key := tripWords(city)
	return key != "  " && strings.Contains(tripWords(text), key)
}
func (b *Board) tripMatches(plan tripPlan, cfg Config, live bool) []tripContact {
	guest := map[string]bool{}
	for _, g := range plan.event.Guests {
		guest[strings.ToLower(g.Email)] = true
	}
	profile := map[string]bool{}
	for _, o := range b.Items {
		if o.Kind == "profile" && o.Profile != "" && tripLocal(o.Text, plan.City) {
			profile[o.Profile] = true
		}
	}
	var rows []tripContact
	for _, p := range b.People {
		if p.Muted || strings.TrimSpace(p.Name) == "" || p.ID == "" || sameProfile(p.Profile, cfg.Account) || p.Email != "" && strings.EqualFold(p.Email, cfg.Email) {
			continue
		}
		var why string
		switch {
		case p.Email != "" && guest[strings.ToLower(p.Email)]:
			why = "On the guest list"
		case tripLocal(p.Note, plan.City):
			why = "Contact note mentions " + plan.City
		case profile[p.Profile]:
			why = "Profile mentions " + plan.City
		default:
			continue
		}
		m := tripContact{ID: p.ID, Name: p.Name, Why: why, Star: p.Star, OfferID: relKey("meet", plan.ID, p.ID)}
		if !live || cfg.Gmail.CanSend && cfg.Email != "" {
			m.Email = p.Email
		}
		if profileRE.MatchString(p.Profile) && (!live || cfg.Write && cfg.Account != "") {
			m.Profile = p.Profile
		}
		if m.Profile != "" || m.Email != "" {
			rows = append(rows, m)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Star != rows[j].Star {
			return rows[i].Star
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}
func (i tripInvite) held() bool {
	if i.Reply == "declined" {
		return false
	}
	switch i.Status {
	case "review", "approved", "sending", "unknown", "confirmed", "simulated":
		return true
	}
	return false
}
func (b *Board) tripBusy(now time.Time, except string) []travel.Interval {
	var busy []travel.Interval
	for _, e := range b.Agenda.events(now) {
		if !e.Free {
			busy = append(busy, travel.Interval{Start: e.Start, End: e.End})
		}
	}
	for _, v := range b.Trips.Invites {
		if v.CardID != except && v.held() {
			busy = append(busy, v.Interval)
		}
	}
	return busy
}

func (b *Board) tripDetails(plan tripPlan, now time.Time, cfg Config, live bool) *tripDay {
	result := &tripDay{Plan: plan}
	held := map[string]bool{}
	for _, i := range b.Trips.Invites {
		if i.ID == plan.ID {
			result.Invites = append(result.Invites, i)
		}
		if i.held() && strings.EqualFold(i.City, plan.City) && plan.window.Overlaps(i.Interval) {
			held[i.PersonID] = true
		}
	}
	if b.Agenda.Google.More || b.Agenda.File.More {
		return result
	}
	for _, m := range b.tripMatches(plan, cfg, live) {
		if !held[m.ID] {
			result.Matches = append(result.Matches, m)
			if len(result.Matches) == 32 {
				break
			}
		}
	}
	if len(result.Matches) > 0 {
		result.Slots = plan.window.Slots(now, b.tripBusy(now, ""))
	}
	return result
}

// A calendar edit, removal, conflict or an upgrade from a manual plan
// invalidates pending requests. Anything already sent keeps its history.
func (b *Board) reconcileVisits(now time.Time) {
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Trip == nil || c.Status != "review" && c.Status != "approved" || b.allowedTrip(*c, now) == nil {
			continue
		}
		c.Rev++
		c.Status = "closed"
		c.ApprovedHash = ""
		c.Result = "The calendar visit or meeting time changed."
		c.At, c.Approved, c.Expires = 0, 0, 0
	}
	b.recordTrips(now)
}

// Cards rotate at midnight. Keep the delivery state separately so an accepted
// meeting can still be exported on a later day without another invitation.
func (b *Board) recordTrips(now time.Time) {
	t := &b.Trips
	for i := range t.Invites {
		invite := &t.Invites[i]
		if c := b.card(invite.CardID); c != nil {
			invite.Status = c.Status
		} else if invite.Status == "review" || invite.Status == "approved" {
			invite.Status = "expired"
		}
	}
}
func (c Card) validateTrip() error {
	bind := c.Trip
	if bind == nil {
		return nil
	}
	if c.Mail != nil || c.Idea != nil || c.Network != "" || bind.ID == "" || bind.PersonID == "" || bind.Start >= bind.End || !strings.Contains(c.Body, bind.Label) || !strings.Contains(c.Body, bind.City) || bind.Place != "" && !strings.Contains(c.Body, bind.Place) {
		return errors.New("Keep the exact meeting time and location in the invitation. Choose a new slot in Calendar to change them.")
	}
	if c.Kind == "email" {
		return gmail.ValidateNew(c.Account, c.Name, c.Title, c.Body)
	}
	if c.Kind != "message" || c.Name != bind.Name || c.URL != c.Profile {
		return ErrStale
	}
	return nil
}
func (b *Board) allowedTrip(c Card, now time.Time) error {
	if c.Trip == nil {
		return nil
	}
	if err := c.validateTrip(); err != nil {
		return err
	}
	v := c.Trip
	plan, ok := b.Agenda.findVisit(v.ID, now)
	if !ok || b.Agenda.Google.More || b.Agenda.File.More || v.Start < plan.window.Start.UnixMilli() || v.End > plan.window.End.UnixMilli() || v.City != plan.City || v.Zone != plan.Zone || v.Start <= now.Add(10*time.Minute).UnixMilli() || !v.Free(b.tripBusy(now, c.ID)) {
		return errors.New("The proposed time is no longer available. Pick another slot in Calendar.")
	}
	found := false
	for _, invite := range b.Trips.Invites {
		if invite.CardID == c.ID && invite.tripBinding == *v && invite.held() && invite.Channel == c.Kind {
			found = true
		}
	}
	if !found {
		return ErrStale
	}
	for _, m := range b.tripMatches(plan, Config{}, false) {
		if m.ID == v.PersonID && m.Name == v.Name && (c.Kind == "email" && m.Email == c.Name || c.Kind == "message" && m.Profile == c.Profile) {
			return nil
		}
	}
	return ErrStale
}
func (b *Board) tripDraft(p tripParams, plan tripPlan, cfg Config, live bool, now time.Time) error {
	if p.Place != "" && !tripField(p.Place, 120) {
		return errors.New("Enter a short venue name.")
	}
	for _, invite := range b.Trips.Invites {
		if invite.ID == plan.ID && invite.PersonID == p.PersonID && invite.held() {
			return errors.New("This contact already has an active invitation for the trip.")
		}
	}
	details := b.tripDetails(plan, now, cfg, live)
	var who tripContact
	for _, m := range details.Matches {
		if m.ID == p.PersonID && m.Name == p.Name {
			who = m
			break
		}
	}
	if who.ID == "" || p.Destination == "" {
		return ErrStale
	}
	var slot travel.Slot
	for _, s := range details.Slots {
		if s.Kind == p.Kind && s.Start == p.Start {
			slot = s
			break
		}
	}
	if slot.Start == 0 {
		return errors.New("That time is no longer available. Pick a different slot.")
	}
	bind := &tripBinding{Interval: slot.Interval, ID: plan.ID, PersonID: who.ID, Name: who.Name, Kind: slot.Kind, Place: p.Place, City: plan.City, Zone: plan.Zone, Label: slot.Label}
	place := plan.City
	if p.Place != "" {
		place = p.Place + ", " + place
	}
	ask := map[string]string{"Coffee": "coffee", "Meeting": "a meeting", "Dinner": "dinner"}[slot.Kind]
	body := fmt.Sprintf("Hi %s, would you be up for %s in %s on %s? If another time works better, let me know.", strings.Fields(who.Name)[0], ask, place, slot.Label)
	c := Card{Kind: p.Channel, Trip: bind, Source: "Calendar", Body: body, Title: slot.Kind + " in " + plan.City, Target: slot.Label + " · " + who.Name, Reason: who.Why + " · " + plan.event.Title}
	switch p.Channel {
	case "email":
		if p.Destination != who.Email {
			return ErrStale
		}
		c.Name, c.Account = who.Email, cfg.Email
		if !live {
			c.Account = "demo@example.test"
		}
	case "message":
		if p.Destination != who.Profile {
			return ErrStale
		}
		c.Profile, c.Name, c.URL, c.Account = who.Profile, who.Name, who.Profile, cfg.Account
		if !live {
			c.Account = "Demo profile"
		}
		if err := b.socialCheck(c); err != nil {
			return err
		}
	default:
		return ErrStale
	}
	if err := c.validate(); err != nil {
		return err
	}
	if err := b.add(c, now); err != nil {
		return err
	}
	b.Trips.Invites = append(b.Trips.Invites, tripInvite{tripBinding: *bind, CardID: b.Cards[len(b.Cards)-1].ID, Status: "review", Channel: c.Kind, Destination: p.Destination})
	return nil
}

func (a *Engine) tripsCommand(method string, p Params) (any, error) {
	q := p.Trip
	now := a.now()
	if p.Live != a.st.Live {
		return nil, ErrStale
	}
	if method == "tripsICS" {
		for _, v := range a.st.board().Trips.Invites {
			if v.CardID != p.ID || v.Reply != "accepted" || !(v.Status == "confirmed" || v.Status == "simulated" && !p.Live) {
				continue
			}
			location := v.City
			if v.Place != "" {
				location = v.Place + ", " + location
			}
			return Object{"Name": "Circle-" + v.Kind + "-" + clip(v.CardID, 8) + ".ics", "Text": travel.Calendar(v.CardID, v.Kind+" with "+v.Name, location, v.Interval, now)}, nil
		}
		return nil, errors.New("Record an accepted invitation before saving a local event.")
	}
	err := a.mutate(func(s *State, b *Board) error {
		t := &b.Trips
		plan, ok := b.Agenda.findVisit(q.ID, now)
		if !ok {
			return ErrStale
		}
		switch method {
		case "tripsDraft":
			return b.tripDraft(q, plan, s.Settings, s.Live, now)
		case "tripsRSVP":
			if q.Reply != "accepted" && q.Reply != "declined" {
				return ErrStale
			}
			for i := range t.Invites {
				v := &t.Invites[i]
				if v.ID != q.ID || v.CardID != p.ID || !(v.Status == "confirmed" || !s.Live && v.Status == "simulated") || v.Reply != "" {
					continue
				}
				if q.Reply == "accepted" && !v.Free(b.tripBusy(now, v.CardID)) {
					return errors.New("This time now overlaps an event or its buffer. Check Calendar before confirming.")
				}
				v.Reply = q.Reply
				return nil
			}
			return ErrStale
		}
		return errors.New("Unknown trip action.")
	})
	return true, err
}
func (b *Board) demoTrips(now time.Time) {
	if len(b.People) < 2 {
		return
	}
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		return
	}
	from := now.In(london).AddDate(0, 0, 2)
	start := time.Date(from.Year(), from.Month(), from.Day(), 11, 0, 0, 0, london)
	e := calendar.Event{ID: id(), Source: "Demo", Title: "Conference in London", Location: "Shoreditch, London", Start: start.UnixMilli(), End: start.Add(90 * time.Minute).UnixMilli(), StartZone: london.String(), EndZone: london.String()}
	for _, p := range b.People[:2] {
		if p.Email != "" {
			e.Guests = append(e.Guests, calendar.Guest{Name: p.Name, Email: p.Email})
		}
	}
	b.Agenda.File.Events = append(b.Agenda.File.Events, e)
}
func (a *Engine) tripsOffers(view any) []offer {
	obj, _ := view.(Object)
	items, _ := obj["Items"].([]agendaItem)
	var out []offer
	for _, row := range items {
		current := row.Visit
		if current == nil || len(current.Slots) == 0 {
			continue
		}
		for _, m := range current.Matches {
			score := 65
			if m.Star {
				score = 86
			}
			out = append(out, offer{ID: m.OfferID, Title: "Meet " + m.Name + " in " + current.Plan.City, Why: m.Why + " · " + current.Slots[0].Day, PersonID: m.ID, Label: "Plan meeting", Score: score, At: current.Slots[0].Start})
			if len(out) == 8 {
				return out
			}
		}
	}
	return out
}
