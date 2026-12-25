package app

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/sources"
)

// Evidence is derived on demand. Removing a chat, changing an account or
// muting a person therefore also removes its contribution to a hypothesis.
// Only the owner's own notes and explicit tracking decisions persist here.
type RadarLog struct {
	Added map[string]radarManual
	Flags map[string]radarFlag
}
type radarManual struct {
	Kind, Title, Text, URL, PersonID string
	At                               int64
}
type radarFlag struct {
	Kind, Note string
	Watched    bool
	At, Hidden int64
}
type radarParams struct {
	ID, Rev, Kind, Title, Text, URL, PersonID, Body string
}
type radarPage struct {
	Categories                                 []radarCategory
	Leads                                      []radarLead
	Public, Private, Watched, Hidden, Excluded int
	Personalized                               bool
}
type radarCategory struct {
	ID, Label, Question string
}
type radarLead struct {
	ID, Rev, Title, Kind, Note, Confidence, Query string
	At                                            int64
	Score, Reports, Voices                        int
	Proof                                         []radarProof
	Fit                                           []radarConnection
	Reasons                                       []string
	Manual, Private, Expired, Watched, Hidden     bool
}
type radarProof struct {
	Source, Name, Text, PersonID, URL, IdeaID, Cue string
	At                                             int64
	sourceKey                                      string
}
type radarConnection struct {
	ID, Name, Reason string
	Star, CanMessage bool
}

var businessCategories = []radarCategory{
	{"venture", "Venture investment", "What evidence distinguishes sustained customer demand from a one-time launch spike?"},
	{"partner", "Partnerships", "Where would a technical or distribution partner make the biggest difference today?"},
	{"customer", "Potential customers", "Which part of this process costs the team the most time right now?"},
	{"advisory", "Advisory roles", "What outcome would make an advisor genuinely useful over the next three months?"},
	{"ma", "Mergers & acquisitions", "How do you distinguish a genuine strategic fit from a passing industry rumor?"},
	{"talent", "Exceptional talent", "What was the hardest technical decision behind that work?"},
	{"need", "Unsolved market needs", "How often does this come up and which workarounds have you already tried?"},
	{"speaking", "Speaking & podcasts", "What would you like the audience to be able to do differently after the session?"},
	{"intro", "Commercial introductions", "What kind of connection would be useful, and what could I share with their permission?"},
}

func businessCategory(key string) radarCategory {
	for _, c := range businessCategories {
		if c.ID == key {
			return c
		}
	}
	return radarCategory{}
}

func (b *Board) recordRadar(now time.Time) {
	for id, f := range b.Radar.Flags {
		if f.Hidden > 0 && f.Hidden < now.AddDate(0, 0, -56).UnixMilli() {
			f.Hidden = 0
			b.Radar.Flags[id] = f
		}
		if !f.Watched && f.Note == "" && f.Hidden == 0 {
			delete(b.Radar.Flags, id)
		}
	}
}

func (a *Engine) radarView() any { return a.businessPage() }
func (a *Engine) businessPage() radarPage {
	b, now := a.st.board(), a.now()
	idx := newBusinessIndex(b, a.st.Live, a.st.Settings, now)
	idx.discover(b)
	idx.manual(b)
	return idx.report(b)
}
func (a *Engine) radarOffers(view any) []offer {
	v, ok := view.(radarPage)
	if !ok {
		return nil
	}
	var result []offer
	seen := map[string]bool{}
	for _, lead := range v.Leads {
		// Hub summaries may reach the writer. Only public evidence goes there.
		if lead.Private || lead.Hidden || lead.Expired || lead.Manual || len(lead.Proof) == 0 || seen[lead.Kind] {
			continue
		}
		e := lead.Proof[0]
		title := businessCategory(lead.Kind).Label + " · " + lead.Title
		why := lead.Confidence + ". " + clip(e.Text, 135)
		result = append(result, offer{ID: lead.ID, Title: clip(title, 170), Why: why, PersonID: e.PersonID, URL: e.URL, Label: "Inspect lead", Score: lead.Score, At: lead.At})
		seen[lead.Kind] = true
		if len(result) >= 6 {
			break
		}
	}
	return result
}
func (b *Board) addBusinessLead(v radarParams, now time.Time) (string, error) {
	title, body, link := strings.TrimSpace(v.Title), strings.TrimSpace(v.Text), strings.TrimSpace(v.URL)
	if len(b.Radar.Added) >= 100 {
		return "", errors.New("Remove an older manual lead before adding another.")
	}
	if businessCategory(v.Kind).ID == "" || title == "" || len([]rune(title)) > 120 || body == "" || len([]rune(body)) > 900 {
		return "", errors.New("Choose a category, a title of up to 120 characters and up to 900 characters of evidence.")
	}
	if link != "" && !sources.PublicURL(link) {
		return "", errors.New("Use a public HTTPS link without credentials.")
	}
	if v.PersonID != "" {
		i := b.contactIndex(v.PersonID)
		if i < 0 || b.People[i].Muted {
			return "", ErrStale
		}
	}
	for _, old := range b.Radar.Added {
		if old.Kind == v.Kind && strings.EqualFold(title, old.Title) {
			return "", errors.New("A lead with this title already exists in this category.")
		}
	}
	if b.Radar.Added == nil {
		b.Radar.Added = map[string]radarManual{}
	}
	if b.Radar.Flags == nil {
		b.Radar.Flags = map[string]radarFlag{}
	}
	key := id()
	b.Radar.Added[key] = radarManual{v.Kind, title, body, link, v.PersonID, now.UnixMilli()}
	b.Radar.Flags[key] = radarFlag{Kind: v.Kind, Watched: true, At: now.UnixMilli()}
	return key, nil
}
func (a *Engine) radarCommand(method string, p Params) (any, error) {
	v, now := p.Radar, a.now()
	var item radarLead
	if method != "radarAdd" {
		for _, c := range a.businessPage().Leads {
			if c.ID == v.ID {
				item = c
				break
			}
		}
		if item.ID == "" || item.Rev != v.Rev {
			return nil, errors.New("The evidence or watch status changed. Review this lead again.")
		}
	}
	var result any
	e := a.mutate(func(s *State, b *Board) error {
		if method == "radarAdd" {
			var err error
			result, err = b.addBusinessLead(v, now)
			return err
		}
		h := &b.Radar
		if h.Flags == nil {
			h.Flags = map[string]radarFlag{}
		}
		f, exists := h.Flags[item.ID]
		if !exists && len(h.Flags) >= 400 {
			return errors.New("Clear an older note, dismissed lead or watch first.")
		}
		f.Kind, f.At = item.Kind, now.UnixMilli()
		switch method {
		case "radarWatch":
			f.Watched = !f.Watched
			if f.Watched {
				f.Hidden = 0
			}
		case "radarDismiss":
			f.Hidden = now.UnixMilli()
		case "radarRestore":
			f.Hidden = 0
		case "radarNote":
			f.Note = strings.TrimSpace(v.Text)
			if len([]rune(f.Note)) > 2000 {
				return errors.New("Keep this note under 2,001 characters.")
			}
			if f.Note != "" {
				f.Watched = true
			}
		case "radarDelete":
			if !item.Manual && !item.Expired {
				return ErrStale
			}
			delete(h.Flags, v.ID)
			delete(h.Added, v.ID)
			return nil
		case "radarDraft":
			if s.Paused || item.Hidden || item.Expired {
				return errors.New("Resume the agent and choose an active lead.")
			}
			if !slices.ContainsFunc(item.Fit, func(person radarConnection) bool { return person.ID == v.PersonID && person.CanMessage }) {
				return ErrStale
			}
			i := b.contactIndex(v.PersonID)
			if i < 0 {
				return ErrStale
			}
			person := b.People[i]
			if v.Body != strings.TrimSpace(v.Body) || v.Body == "" || !ampSafe(v.Body) || len([]rune(v.Body)) > 650 {
				return errors.New("Use 1–650 characters without links, contact details or private information.")
			}
			err := b.socialDraft(Params{Kind: "message", ID: person.ID, Name: person.Name, Profile: person.Profile, Body: v.Body}, s.Settings.Account, s.Live, now)
			if err != nil {
				return err
			}
			card := &b.Cards[len(b.Cards)-1]
			card.Source = "Business Radar"
			card.Reason = "An exploratory question about " + businessCategory(item.Kind).Label + "."
			result = card.ID
			return nil
		default:
			return ErrStale
		}
		h.Flags[item.ID] = f
		return nil
	})
	return result, e
}

func (x *businessIndex) manual(b *Board) {
	for id, v := range b.Radar.Added {
		who := x.people[v.PersonID]
		ref := radarProof{Source: "Your entry", Name: who.Name, Text: v.Text, URL: v.URL, At: v.At, PersonID: who.ID, Cue: "Manual hypothesis", sourceKey: "manual"}
		x.groups[id] = &businessGroup{lead: radarLead{ID: id, Kind: v.Kind, Title: v.Title, At: v.At, Private: true, Manual: true, Proof: []radarProof{ref}}}
	}
}
func (x *businessIndex) report(b *Board) radarPage {
	out := radarPage{Categories: businessCategories, Personalized: x.personal, Private: x.private, Public: x.public}
	present := map[string]bool{}
	repeated := map[string]bool{}
	ids := make([]string, 0, len(x.groups))
	for key := range x.groups {
		ids = append(ids, key)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, c := x.groups[ids[i]], x.groups[ids[j]]
		if len(a.lead.Proof) != len(c.lead.Proof) {
			return len(a.lead.Proof) > len(c.lead.Proof)
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		g := x.groups[id]
		lead, ok := x.rank(g, b.Radar.Flags[id], repeated)
		if !ok {
			continue
		}
		if !lead.Manual && x.excluded(g) {
			out.Excluded++
			continue
		}
		out.Leads = append(out.Leads, lead)
		present[id] = true
	}
	for id, f := range b.Radar.Flags {
		if present[id] || !f.Watched && f.Note == "" {
			continue
		}
		v := radarLead{ID: id, Kind: f.Kind, Title: "Waiting for fresh evidence", Expired: true, Private: true, Confidence: "Evidence unavailable", At: f.At}
		v.decorate(f)
		out.Leads = append(out.Leads, v)
	}
	sort.SliceStable(out.Leads, func(i, j int) bool {
		a, c := out.Leads[i], out.Leads[j]
		if a.Score != c.Score {
			return a.Score > c.Score
		}
		if a.At != c.At {
			return a.At > c.At
		}
		return a.ID < c.ID
	})
	// Keep the payload bounded without dropping saved or dismissed items.
	counts := map[string]int{}
	keep := out.Leads[:0]
	for _, lead := range out.Leads {
		if lead.Hidden {
			out.Hidden++
		} else if lead.Watched {
			out.Watched++
		}
		if !lead.Hidden && !lead.Watched && !lead.Manual && lead.Note == "" {
			if counts[lead.Kind] >= 16 {
				continue
			}
			counts[lead.Kind]++
		}
		keep = append(keep, lead)
	}
	out.Leads = keep
	return out
}
func (v *radarLead) decorate(f radarFlag) {
	v.Watched, v.Hidden, v.Note = f.Watched, f.Hidden != 0, f.Note
	v.Rev = relKey(v.ID, fmt.Sprint(f, v.Proof, v.Fit, v.Score))
}
