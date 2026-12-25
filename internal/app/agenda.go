package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/calendar"
)

type AgendaLog struct {
	Google, File     calendar.Result
	Notes            map[string]string
	Drafts           map[string]agendaDraft
	Synced, Imported int64
}
type agendaDraft struct{ EventID, Revision, CardID string }
type agendaItem struct {
	calendar.Event
	Visit                             *tripDay `json:",omitempty"`
	Revision, Note, Prompt, Suggested string
	Queued                            []string
}

func seedAgenda(b *Board, t time.Time) {
	if len(b.People) < 2 {
		return
	}
	for i, v := range []struct {
		title, email string
		delta        time.Duration
	}{{"Release checks for AI-generated code", "maya.chen@example.com", time.Hour}, {"Developer community launch", "alex.rivera@example.com", -2 * time.Hour}} {
		p := &b.People[i]
		if p.Email == "" {
			p.Email = v.email
		}
		start := t.Add(v.delta).Truncate(15 * time.Minute)
		e := calendar.Event{ID: id(), Title: v.title, Start: start.UnixMilli(), End: start.Add(30 * time.Minute).UnixMilli(), Source: "Demo", Guests: []calendar.Guest{{Name: p.Name, Email: p.Email}}}
		b.Agenda.File.Events = append(b.Agenda.File.Events, e)
	}
}
func eventRevision(e calendar.Event) string {
	data, _ := json.Marshal(e)
	return digest(data)
}
func agendaKey(id, email string) string { return digest([]byte(id + "|" + strings.ToLower(email))) }
func (g AgendaLog) events(now time.Time) []calendar.Event {
	var events []calendar.Event
	first, last := now.AddDate(0, 0, -7).UnixMilli(), now.AddDate(0, 0, 14).UnixMilli()
	for _, source := range []calendar.Result{g.Google, g.File} {
		for _, e := range source.Events {
			if e.End > first && e.Start < last {
				events = append(events, e)
			}
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Start < events[j].Start })
	return events
}
func (a *Engine) agendaView() any {
	b := a.st.board()
	g := &b.Agenda
	var rows []agendaItem
	now, cfg := a.now(), a.st.Settings
	if !a.st.Live {
		cfg = Config{}
	}
	for _, e := range g.events(now) {
		item := agendaItem{Event: e, Revision: eventRevision(e), Note: g.Notes[e.ID]}
		if plan, ok := g.visit(e, now); ok {
			item.Visit = b.tripDetails(plan, now, cfg, a.st.Live)
		}
		item.Prompt, item.Suggested = agendaContent(e.Title)
		for _, attendee := range e.Guests {
			if _, ok := g.Drafts[agendaKey(e.ID, attendee.Email)]; ok {
				item.Queued = append(item.Queued, attendee.Email)
			}
		}
		rows = append(rows, item)
	}
	view := Object{"Items": rows, "Synced": g.Synced, "Imported": g.Imported, "Skipped": g.File.Skipped + g.Google.Skipped, "More": g.File.More || g.Google.More}
	if a.st.Live {
		cfg := a.st.Settings.Calendar
		view["Connected"] = cfg.Connected()
		view["Email"] = cfg.Email
		view["HasGmailClient"] = a.st.Settings.Gmail.ClientID != ""
	}
	return view
}
func (b *Board) guest(email string) *Person {
	for i := range b.People {
		p := &b.People[i]
		if p.Email != "" && strings.EqualFold(p.Email, email) {
			return p
		}
	}
	return nil
}
func (b *Board) agendaQueue(e calendar.Event, p *Person, body string, cfg Config, live bool, now time.Time) error {
	if e.AllDay || e.End > now.UnixMilli() || p == nil || p.Muted || !profileRE.MatchString(p.Profile) {
		return errors.New("Choose an unmuted attendee with a saved LinkedIn profile after the meeting.")
	}
	key := agendaKey(e.ID, p.Email)
	if b.Agenda.Drafts == nil {
		b.Agenda.Drafts = map[string]agendaDraft{}
	}
	if _, exists := b.Agenda.Drafts[key]; exists {
		return errors.New("You already prepared a follow-up for this attendee.")
	}
	found := false
	for _, guest := range e.Guests {
		if strings.EqualFold(guest.Email, p.Email) {
			found = true
			break
		}
	}
	if !found {
		return ErrStale
	}
	if err := b.socialDraft(Params{Kind: "message", ID: p.ID, Name: p.Name, Profile: p.Profile, Body: body}, cfg.Account, live, now); err != nil {
		return err
	}
	c := &b.Cards[len(b.Cards)-1]
	c.Title = "Follow up with " + p.Name
	c.Reason = "A scheduled meeting has ended."
	b.Agenda.Drafts[key] = agendaDraft{EventID: e.ID, Revision: eventRevision(e), CardID: c.ID}
	return nil
}

// Refresh replaces one source at a time. Never keep an approval after its
// meeting changed or disappeared, including cancellation and disconnection.
func (b *Board) applyAgenda(now time.Time, cfg Config, auto bool) {
	b.reconcileVisits(now)
	g := &b.Agenda
	items := g.events(now)
	valid := map[string]string{}
	b.forgetRelations("Calendar")
	for _, e := range items {
		valid[e.ID] = eventRevision(e)
		if e.End > now.UnixMilli() || e.AllDay {
			continue
		}
		for _, person := range e.Guests {
			p := b.guest(person.Email)
			if p == nil || p.Muted {
				continue
			}
			b.relationEntry("Calendar", e.ID, p.Email, "event", e.Title, e.URL, time.UnixMilli(e.Start))
		}
	}
	for key, draft := range g.Drafts {
		if valid[draft.EventID] == draft.Revision {
			continue
		}
		if c := b.card(draft.CardID); c != nil && (c.Status == "review" || c.Status == "approved") {
			c.Rev++
			c.Status = "closed"
			c.ApprovedHash = ""
			c.Result = "Meeting changed or removed. Prepare a new follow-up."
			c.At, c.Approved, c.Expires = 0, 0, 0
		}
		delete(g.Drafts, key)
	}
	for key := range g.Notes {
		if valid[key] == "" {
			delete(g.Notes, key)
		}
	}
	if !auto || cfg.Account == "" || !cfg.Write {
		return
	}
	remaining := 2
	for _, c := range b.Cards {
		if c.Day == day(now) && c.Kind == "message" && strings.HasPrefix(c.Title, "Follow up with ") {
			remaining--
		}
	}
	for i := len(items) - 1; i >= 0 && remaining > 0; i-- {
		e := items[i]
		if e.Source != "Google" || e.End > now.UnixMilli() || now.Sub(time.UnixMilli(e.End)) > 24*time.Hour || len(e.Guests) != 1 || e.AllDay {
			continue
		}
		if city, _ := destination(e); city != "" {
			continue
		}
		p := b.guest(e.Guests[0].Email)
		if p == nil || !p.Star || p.Muted {
			continue
		}
		_, suggested := agendaContent(e.Title)
		if b.agendaQueue(e, p, suggested, cfg, true, now) == nil {
			remaining--
		}
	}
}

// Do not insert untrusted event fields, guest names or personal notes in a draft.
var agendaPrompts = []struct {
	matches          *regexp.Regexp
	prompt, question string
}{
	{regexp.MustCompile(`(?i)\b(ai|code|release|engineering)\b`), "Which failure would make you roll back a release, and how would you catch it?", "Would it help to compare notes on what to test before the next release?"},
	{regexp.MustCompile(`(?i)\b(launch|community|growth)\b`), "What would bring the first ten people back for a second visit?", "Would it help to swap ideas for getting the first few people involved?"},
	{regexp.MustCompile(`(?i)\b(raise|funding|investment)\b`), "What milestone would change your decision?", "What would be most useful to revisit before the next milestone?"},
	{regexp.MustCompile(`(?i)\b(hiring|interview|recruiting)\b`), "What should the person in this role be able to own in three months?", "Would a short list of possible introductions be useful?"},
}

func agendaContent(title string) (string, string) {
	const greeting = "Thanks for taking the time to meet. "
	for _, p := range agendaPrompts {
		if p.matches.MatchString(title) {
			return p.prompt, greeting + p.question
		}
	}
	return "What decision could we make together today, and what would help you take the next step?", greeting + "Is there anything you’d like me to follow up on first?"
}

func (a *Engine) agendaCommand(method string, p Params) (any, error) {
	if p.Live != a.st.Live {
		return nil, ErrStale
	}
	now := a.now()
	cfg := a.st.Settings
	if !a.st.Live && method != "agendaNote" && method != "agendaFollowup" {
		return nil, errors.New("Switch to the personal workspace to connect a calendar.")
	}
	if method == "agendaConnect" || method == "agendaRefresh" {
		if a.st.Paused {
			return nil, errors.New("Resume the agent to check your calendar.")
		}
		if len(a.busy) > 0 {
			return nil, errors.New("Wait for the current task to finish.")
		}
		next := cfg.Calendar
		if method == "agendaConnect" {
			if p.Allow && cfg.Gmail.ClientID != "" {
				next.ClientID, next.ClientSecret = cfg.Gmail.ClientID, cfg.Gmail.ClientSecret
			} else if p.ClientID != "" {
				next.ClientID, next.ClientSecret = strings.TrimSpace(p.ClientID), strings.TrimSpace(p.Secret)
			}
			if len(next.ClientID) > 256 || len(next.ClientSecret) > 1024 || !strings.HasSuffix(next.ClientID, ".apps.googleusercontent.com") {
				return nil, errors.New("Enter a Google desktop OAuth client ID.")
			}
		} else if !next.Connected() {
			return nil, calendar.ErrReconnect
		}
		a.busy["calendar"] = true
		a.changed()
		go a.agendaJob(next, method == "agendaConnect", p.googleAuth)
		return true, nil
	}
	if method != "agendaNote" && len(a.busy) > 0 {
		return nil, errors.New("Wait for current work to finish before changing the calendar.")
	}
	err := a.mutate(func(s *State, b *Board) error {
		g := &b.Agenda
		switch method {
		case "agendaClearFile":
			g.File = calendar.Result{}
			g.Imported = 0
			b.applyAgenda(now, cfg, false)
			b.log(now, "Calendar file removed", "Associated meeting notes and pending follow-ups were cleared.", "")
		case "agendaDisconnect":
			s.Settings.Calendar = calendar.Config{}
			g.Google = calendar.Result{}
			g.Synced = 0
			b.applyAgenda(now, cfg, false)
			b.log(now, "Google Calendar disconnected", "Calendar access was removed from this Mac.", "")
		case "agendaImport":
			account := cfg.Calendar.Email
			if account == "" {
				account = cfg.Email
			}
			result, err := calendar.Import(p.Text, account, now)
			if err != nil {
				return err
			}
			if len(result.Events) == 0 && len(result.Canceled) > 0 {
				// A cancellation-only update removes just its own occurrences.
				var kept []calendar.Event
				for _, old := range g.File.Events {
					if !result.Canceled[old.ID] {
						kept = append(kept, old)
					}
				}
				if len(kept) == len(g.File.Events) {
					return errors.New("No imported event matched this cancellation.")
				}
				g.File.Events = kept
				if len(kept) == 0 {
					g.File = calendar.Result{}
					g.Imported = 0
				}
				b.applyAgenda(now, cfg, false)
				b.log(now, "Calendar updated", "Canceled events removed.", "")
				return nil
			}
			result.Canceled = nil
			g.File = result
			g.Imported = now.UnixMilli()
			b.applyAgenda(now, cfg, false)
			b.log(now, "Calendar file imported", fmt.Sprintf("%d events. %d skipped or outside the window.", len(result.Events), result.Skipped), "")
		case "agendaNote", "agendaFollowup":
			for _, e := range g.events(now) {
				if e.ID != p.ID || eventRevision(e) != p.Data {
					continue
				}
				if method == "agendaNote" {
					if g.Notes == nil {
						g.Notes = map[string]string{}
					}
					if g.Notes[e.ID] != p.Note {
						return ErrStale
					}
					g.Notes[e.ID] = clip(p.Text, 1200)
					return nil
				}
				contact := b.guest(p.Email)
				if contact == nil || contact.ID != p.OtherID || contact.Profile != p.Profile || contact.Name != p.Name {
					return ErrStale
				}
				return b.agendaQueue(e, contact, p.Body, cfg, s.Live, now)
			}
			return ErrStale
		default:
			return errors.New("Unknown calendar operation.")
		}
		return nil
	})
	return true, err
}
func (a *Engine) agendaJob(next calendar.Config, connect bool, auth GoogleAuth) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	var err error
	if connect {
		if auth != nil {
			next, err = auth.Agenda(ctx, next)
		} else {
			next, err = next.Connect(ctx, func(u string) { a.emit("oauth", u) })
		}
		if err == nil {
			a.mu.Lock()
			err = a.mutate(func(s *State, b *Board) error {
				if !s.Live || s.Paused {
					return ErrStale
				}
				s.Settings.Calendar = next
				b.log(a.now(), "Google Calendar connected", "Read-only event access granted.", "")
				return nil
			})
			a.mu.Unlock()
		}
	}
	if err == nil {
		err = a.refreshAgenda(ctx)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.busy, "calendar")
	if err != nil {
		_ = a.mutate(func(_ *State, b *Board) error { b.log(a.now(), "Calendar stopped", err.Error(), ""); return nil })
		a.emit("notice", err.Error())
	}
	a.changed()
}
func (a *Engine) refreshAgenda(ctx context.Context) error {
	a.mu.Lock()
	cfg := a.st.Settings.Calendar
	now := a.now()
	active := a.st.Live && !a.st.Paused && cfg.Connected()
	a.mu.Unlock()
	if !active {
		return nil
	}
	current := func(s *State) bool {
		live := s.Settings.Calendar
		return s.Live && live.Subject == cfg.Subject && live.Email == cfg.Email && live.ClientID == cfg.ClientID && live.RefreshToken == cfg.RefreshToken
	}
	result, err := cfg.Read(ctx, now, func(next calendar.Config) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		err := a.mutate(func(s *State, _ *Board) error {
			if !current(s) {
				return ErrStale
			}
			s.Settings.Calendar = next
			return nil
		})
		if err == nil {
			cfg = next
		}
		return err
	})
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mutate(func(s *State, b *Board) error {
		if !current(s) || s.Paused {
			return ErrStale
		}
		b.Agenda.Google = result
		b.Agenda.Synced = a.now().UnixMilli()
		b.applyAgenda(a.now(), s.Settings, true)
		b.log(a.now(), "Calendar refreshed", fmt.Sprintf("%d events in the next 14 days and previous week.", len(result.Events)), "")
		return nil
	})
}
