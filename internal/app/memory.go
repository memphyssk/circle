package app

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type MemoryLog struct {
	Facts     map[string]memoryFact
	Dismissed map[string]int64
}
type memoryFact struct {
	ID, Person, Kind, Text, Topic, Date, Source, URL, Origin string
	At, Updated                                              int64
	Rev                                                      int
	Annual, Done                                             bool
	// LastDone lets an annual reminder advance exactly once when completed.
	LastDone string
}
type memoryParams struct {
	ID, Person, Kind, Text, Topic, Date, Channel, Identity string
	Rev                                                    int
	Annual                                                 bool
}
type memoryRow struct {
	memoryFact
	Next, CardID, Status string
}
type memoryPerson struct {
	ID, Name, Identity string
	Channels           []string
	Star, Muted        bool
}
type memoryPage struct {
	Facts      []memoryRow
	Candidates []memoryFact
	People     []memoryPerson
	Kinds      []Object
	Today      string
}

func memoryIdentity(p Person) string { return relKey(p.ID, p.Name, p.Profile, p.Email, p.XProfile) }
func (f memoryFact) next(now time.Time) string {
	if f.Date == "" || f.Done {
		return ""
	}
	if !f.Annual {
		return f.Date
	}
	d, err := time.ParseInLocation(time.DateOnly, f.Date, now.Location())
	if err != nil {
		return ""
	}
	year := max(now.Year(), d.Year())
	for i := 0; i <= 8; i++ {
		// A February 29 anniversary stays on February 29.
		date := time.Date(year+i, d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
		if date.Day() == d.Day() && day(date) >= day(now) && day(date) > f.LastDone {
			return day(date)
		}
	}
	return ""
}
func (b *Board) memoryOrigins() map[string]bool {
	seen := map[string]bool{}
	for _, f := range b.Memory.Facts {
		if f.Origin != "" {
			seen[f.Origin] = true
		}
	}
	return seen
}
func (a *Engine) memoryView() any {
	now := a.now()
	b := a.st.board()
	v := memoryPage{Today: day(now)}
	for _, r := range memoryRules {
		v.Kinds = append(v.Kinds, Object{"ID": r.kind, "Label": r.label})
	}
	styles := map[string]bool{}
	for _, f := range b.Memory.Facts {
		if f.Kind == "style" {
			styles[f.Person] = true
		}
	}
	for _, p := range b.People {
		routes := memoryRoutes(p, a.st.Settings, a.st.Live)
		if styles[p.ID] && len(routes) > 1 {
			if _, _, preferred := b.memoryStyle(p.ID); preferred == routes[1] {
				routes[0], routes[1] = routes[1], routes[0]
			}
		}
		v.People = append(v.People, memoryPerson{ID: p.ID, Name: p.Name, Identity: memoryIdentity(p), Star: p.Star, Muted: p.Muted, Channels: routes})
	}
	sort.SliceStable(v.People, func(i, j int) bool {
		x, y := v.People[i], v.People[j]
		if x.Star != y.Star {
			return x.Star
		}
		return x.Name < y.Name
	})
	cards := map[string]Card{}
	for _, c := range b.Cards {
		if c.Memory != nil {
			cards[c.Memory.EntryID] = c
		}
	}
	for _, f := range b.Memory.Facts {
		row := memoryRow{memoryFact: f, Next: f.next(now)}
		if c, ok := cards[f.ID]; ok && c.Memory.Rev == f.Rev && (!f.Annual || c.Memory.Date == row.Next) {
			row.CardID, row.Status = c.ID, c.Status
		}
		v.Facts = append(v.Facts, row)
	}
	sort.Slice(v.Facts, func(i, j int) bool {
		x, y := v.Facts[i], v.Facts[j]
		if x.Next != y.Next {
			return x.Next != "" && (y.Next == "" || x.Next < y.Next)
		}
		if x.At != y.At {
			return x.At > y.At
		}
		return x.ID < y.ID
	})
	v.Candidates = b.memoryCandidates(now, b.memoryOrigins())
	return v
}
func (a *Engine) memoryOffers(view any) []offer {
	v, ok := view.(memoryPage)
	if !ok {
		return nil
	}
	byID := map[string]memoryPerson{}
	for _, p := range v.People {
		byID[p.ID] = p
	}
	now := a.now()
	var out []offer
	for _, x := range v.Facts {
		p := byID[x.Person]
		if p.ID == "" || p.Muted || x.Next == "" || x.Next > day(now.AddDate(0, 0, 7)) || x.Status != "" {
			continue
		}
		score := 60
		switch {
		case x.Next == day(now):
			score = 90
		case x.Next < day(now):
			score = 80
		case x.Next == day(now.AddDate(0, 0, 1)):
			score = 74
		}
		if p.Star {
			score += 5
		}
		date, _ := time.ParseInLocation(time.DateOnly, x.Next, now.Location())
		out = append(out, offer{ID: "memory-" + relKey(x.ID, x.Next), Title: p.Name + " · " + memoryLabel(x.Kind), Why: "You saved a reminder for " + x.Next + ".", Score: score, PersonID: p.ID, At: date.UnixMilli(), Label: "View reminder"})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out[:min(8, len(out))]
}
func (b *Board) recordMemory(now time.Time) {
	for k, t := range b.Memory.Dismissed {
		if t < now.AddDate(-1, 0, 0).UnixMilli() {
			delete(b.Memory.Dismissed, k)
		}
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Memory == nil {
			continue
		}
		f, ok := b.Memory.Facts[c.Memory.EntryID]
		if c.Status == "confirmed" && ok && c.Memory.Rev == f.Rev && c.Memory.Date != "" && !f.Done {
			if f.Annual {
				f.LastDone = c.Memory.Date
			} else {
				f.Done = true
			}
			b.Memory.Facts[f.ID] = f
		}
		if (c.Status == "review" || c.Status == "approved") && b.allowedMemory(*c, now) != nil {
			c.Status, c.Result, c.ApprovedHash = "closed", "Memory, reminder or recipient changed. Nothing sent.", ""
			c.Approved, c.At, c.Expires = 0, 0, 0
			c.Rev++
		}
	}
}
func (a *Engine) memoryCommand(method string, p Params) (any, error) {
	now := a.now()
	req := p.Memory
	result := ""
	err := a.mutate(func(s *State, b *Board) error {
		i := b.contactIndex(req.Person)
		if i < 0 || req.Identity != memoryIdentity(b.People[i]) {
			return ErrStale
		}
		who := b.People[i]
		if b.Memory.Facts == nil {
			b.Memory.Facts = map[string]memoryFact{}
		}
		if b.Memory.Dismissed == nil {
			b.Memory.Dismissed = map[string]int64{}
		}
		f, found := b.Memory.Facts[req.ID]
		if found && (f.Person != who.ID || req.Rev != f.Rev) {
			return ErrStale
		}
		if !found && req.Rev != 0 {
			return ErrStale
		}
		if !found && req.ID != "" {
			for _, x := range b.memoryCandidates(now, b.memoryOrigins()) {
				if x.ID == req.ID && x.Person == who.ID {
					f = x
					break
				}
			}
			if f.ID == "" {
				return ErrStale
			}
			f.Origin = f.ID
		}
		if found {
			for _, c := range b.Cards {
				if c.Memory != nil && c.Memory.EntryID == f.ID && c.Status == "sending" {
					return errors.New("Wait for the current delivery before editing this memory.")
				}
			}
		}
		switch method {
		case "memoryDismiss":
			if found || f.Origin == "" {
				return ErrStale
			}
			b.Memory.Dismissed[f.Origin] = now.UnixMilli()
			return nil
		case "memoryDelete":
			if !found {
				return ErrStale
			}
			if f.Origin != "" {
				b.Memory.Dismissed[f.Origin] = now.UnixMilli()
			}
			delete(b.Memory.Facts, f.ID)
			return nil
		case "memoryDone":
			if !found {
				return ErrStale
			}
			if f.Annual {
				if p.Allow {
					if req.Date == "" || req.Date != f.next(now) {
						return ErrStale
					}
					f.LastDone = req.Date
				} else {
					f.LastDone = ""
				}
			} else {
				f.Done = p.Allow
			}
		case "memoryDraft":
			if !found || f.Done || f.next(now) != req.Date {
				return ErrStale
			}
			key, err := b.memoryDraft(f, who, req.Channel, s, now)
			result = key
			return err
		case "memorySave":
			text, topic := strings.TrimSpace(req.Text), strings.TrimSpace(req.Topic)
			if memoryLabel(req.Kind) == "" || text == "" || len([]rune(text)) > 480 {
				return errors.New("Choose a category and enter up to 480 characters.")
			}
			if len([]rune(topic)) > 90 || strings.ContainsAny(topic, "\r\n@") || linkRE.MatchString(topic) {
				return errors.New("Use a short topic without links or handles.")
			}
			if req.Date != "" {
				date, err := time.Parse(time.DateOnly, req.Date)
				if err != nil || date.Year() < 1900 || date.Year() > 9999 {
					return errors.New("Check the reminder date.")
				}
			} else if req.Annual {
				return errors.New("Pick a date for the yearly reminder.")
			}
			if !found {
				f.ID = id()
				if f.At == 0 {
					f.At = now.UnixMilli()
					f.Source = "Your note"
				}
				f.Person = who.ID
			}
			if f.Date != req.Date || f.Annual != req.Annual {
				f.Done = false
				f.LastDone = ""
			}
			f.Kind, f.Text, f.Topic, f.Date, f.Annual = req.Kind, text, topic, req.Date, req.Annual
		default:
			return ErrStale
		}
		f.Rev++
		f.Updated = now.UnixMilli()
		b.Memory.Facts[f.ID] = f
		result = f.ID
		return nil
	})
	return result, err
}
func (b *Board) demoMemory(now time.Time) {
	if len(b.People) < 4 {
		return
	}
	b.Memory.Facts = map[string]memoryFact{}
	seed := func(i int, kind, note, topic string, due int) {
		f := memoryFact{ID: id(), Person: b.People[i].ID, Kind: kind, Text: note, Topic: topic, At: now.AddDate(0, 0, -7).UnixMilli(), Source: "Your note", Rev: 1}
		if due >= 0 {
			f.Date = day(now.AddDate(0, 0, due))
		}
		f.Annual = kind == "birthday" || kind == "anniversary"
		b.Memory.Facts[f.ID] = f
	}
	seed(0, "thanks", "Maya shared a practical checklist for our pilot. Thank her and share what worked.", "the review checklist", 0)
	seed(0, "style", "Prefers short emails with one question.", "", -1)
	seed(1, "launch", "Alex plans to invite the first design partners.", "the developer preview", 4)
	seed(3, "anniversary", "First met at the accessibility meetup.", "our first accessibility meetup", 11)
	b.relationEntry("Gmail", "demo-memory", b.People[0].Email, "in", "My goal is to help engineers take ownership of code reviews.", "", now.Add(-48*time.Hour))
}
