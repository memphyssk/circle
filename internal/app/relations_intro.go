package app

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// An agreement is an explicit report from the user. Neither sending a
// request nor a model's interpretation of someone's answer counts as consent.
type introParty struct {
	ID, Name, Profile, Evidence string
	Yes                         int64
	Ask, Introduction           string
}
type introPair struct {
	Rev              int
	ID, Topic        string
	A, B             introParty
	Touched          int64
	Declined, Manual bool
}

func introIdentity(a, b introParty, topic string) string {
	return relKey(a.ID, a.Name, a.Profile, b.ID, b.Name, b.Profile, topic)
}
func newPair(a, b Person, topic string) introPair {
	x := introParty{ID: a.ID, Name: a.Name, Profile: a.Profile}
	y := introParty{ID: b.ID, Name: b.Name, Profile: b.Profile}
	if x.ID > y.ID {
		x, y = y, x
	}
	return introPair{ID: introIdentity(x, y, topic), Topic: topic, A: x, B: y}
}
func (b *Board) validParties(v introPair) bool {
	if v.A.ID == v.B.ID || sameProfile(v.A.Profile, v.B.Profile) || introIdentity(v.A, v.B, v.Topic) != v.ID {
		return false
	}
	for _, x := range []introParty{v.A, v.B} {
		i := b.contactIndex(x.ID)
		if i < 0 || b.People[i].Muted || x.Name != b.People[i].Name || x.Profile != b.People[i].Profile || mentionKey(x.Profile) == "" {
			return false
		}
	}
	return true
}
func introYes(t int64, now time.Time) bool {
	return t > now.AddDate(0, 0, -30).UnixMilli() && t <= now.UnixMilli()
}
func (b *Board) introSuggestions(topics map[string]map[string]relationEvent, now time.Time) []introPair {
	var result []introPair
	seen := map[string]bool{}
	for k, v := range b.Relations.Pairs {
		if !b.validParties(v) || !introYes(v.Touched, now) {
			continue
		}
		if !introYes(v.A.Yes, now) {
			v.A.Yes = 0
		}
		if !introYes(v.B.Yes, now) {
			v.B.Yes = 0
		}
		if !v.Declined {
			result = append(result, v)
		}
		seen[k] = true
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Touched == result[j].Touched {
			return result[i].ID < result[j].ID
		}
		return result[i].Touched > result[j].Touched
	})
	byTopic := map[string][]Person{}
	for _, p := range b.People {
		if p.Muted || mentionKey(p.Profile) == "" {
			continue
		}
		for name := range topics[p.ID] {
			byTopic[name] = append(byTopic[name], p)
		}
	}
	var labels []string
	for k := range byTopic {
		labels = append(labels, k)
	}
	sort.Slice(labels, func(i, j int) bool {
		iN, jN := len(byTopic[labels[i]]), len(byTopic[labels[j]])
		if iN == jN {
			return labels[i] < labels[j]
		}
		return iN < jN
	})
	used := map[string]bool{}
	for _, pair := range result {
		used[pair.A.ID] = true
		used[pair.B.ID] = true
	}
	added := 0
	for _, topic := range labels {
		people := byTopic[topic]
		if len(people) < 2 {
			continue
		}
		sort.SliceStable(people, func(i, j int) bool {
			if people[i].Star != people[j].Star {
				return people[i].Star
			}
			return topics[people[i].ID][topic].At > topics[people[j].ID][topic].At
		})
		// Keep suggestions diverse. One suggested pairing per person, based on
		// recent attributed public posts. Never infer whether they already know one another.
		for i, p := range people[:min(len(people), 24)] {
			if used[p.ID] {
				continue
			}
			for _, q := range people[i+1:] {
				if used[q.ID] || sameProfile(p.Profile, q.Profile) {
					continue
				}
				v := newPair(p, q, topic)
				if seen[v.ID] {
					continue
				}
				v.A.Evidence = topics[v.A.ID][topic].URL
				v.B.Evidence = topics[v.B.ID][topic].URL
				result = append(result, v)
				used[p.ID], used[q.ID] = true, true
				added++
				if added == 12 {
					return result
				}
				break
			}
		}
	}
	return result
}

const introSource = "Private introduction"

func (b *Board) validRelationCard(c Card, now time.Time) error {
	if c.QuestionSignal != "" {
		if c.Kind != "message" || c.Network != "" {
			return ErrStale
		}
		for _, p := range b.People {
			if p.Profile == c.Profile && p.Name == c.Name {
				q, ok := b.unanswered(p, b.relationEvents(now)[p.ID], now)
				if ok && !q.Done && q.Source == "LinkedIn" && q.ID == c.QuestionSignal {
					return nil
				}
			}
		}
		return ErrStale
	}
	if !strings.HasPrefix(c.Source, introSource+"/") {
		return nil
	}
	v, ok := b.Relations.Pairs[strings.TrimPrefix(c.Source, introSource+"/")]
	if !ok || v.Declined || !b.validParties(v) || !introYes(v.Touched, now) {
		return ErrStale
	}
	for _, x := range []introParty{v.A, v.B} {
		if x.Profile != c.Profile || x.Name != c.Name || c.Kind != "message" || c.ID == "" {
			continue
		}
		if c.ID == x.Ask && x.Yes == 0 {
			return nil
		}
		if c.ID == x.Introduction && introYes(v.A.Yes, now) && introYes(v.B.Yes, now) {
			return nil
		}
	}
	return errors.New("Introduction permissions changed. Review the connection again.")
}
func (b *Board) checkIntros(now time.Time) {
	for k, v := range b.Relations.Pairs {
		if !b.validParties(v) || !introYes(v.Touched, now) {
			delete(b.Relations.Pairs, k)
			continue
		}
		if !introYes(v.A.Yes, now) {
			v.A.Yes = 0
		}
		if !introYes(v.B.Yes, now) {
			v.B.Yes = 0
		}
		b.Relations.Pairs[k] = v
	}
	for i := range b.Cards {
		c := &b.Cards[i]
		if (c.Status == "review" || c.Status == "approved") && b.validRelationCard(*c, now) != nil {
			c.Status, c.Result, c.ApprovedHash = "closed", "Consent or contact changed. Nothing sent.", ""
			c.Rev++
			c.At, c.Expires, c.Approved = 0, 0, 0
		}
	}
}
func (b *Board) introAction(p Params, method string, s *State, now time.Time) error {
	if b.Relations.Pairs == nil {
		b.Relations.Pairs = map[string]introPair{}
	}
	if method == "relationsPair" {
		i, j := b.contactIndex(p.ID), b.contactIndex(p.OtherID)
		topic := strings.TrimSpace(p.Text)
		if i < 0 || j < 0 || i == j || b.People[i].Profile != p.Profile || b.People[j].Profile != p.URL {
			return ErrStale
		}
		if topic == "" || strings.ContainsAny(topic, "@\r\n") || len([]rune(topic)) > 90 || linkRE.MatchString(topic) {
			return errors.New("Use a short shared interest without links or handles.")
		}
		v := newPair(b.People[i], b.People[j], topic)
		if !b.validParties(v) {
			return errors.New("Choose two different, unmuted LinkedIn contacts.")
		}
		if _, found := b.Relations.Pairs[v.ID]; found {
			return errors.New("These people already have an introduction on this topic.")
		}
		v.Touched, v.Manual = now.UnixMilli(), true
		b.Relations.Pairs[v.ID] = v
		return nil
	}
	var v introPair
	for _, x := range b.relationsView(now).Pairs {
		if x.ID == p.ID {
			v = x
			break
		}
	}
	if v.ID == "" || !b.validParties(v) || v.Declined || p.At != v.Touched || p.Rev != v.Rev {
		return ErrStale
	}
	if s.Live && (sameProfile(v.A.Profile, s.Settings.Account) || sameProfile(v.B.Profile, s.Settings.Account)) {
		return errors.New("Choose two contacts other than yourself.")
	}
	recipient := &v.A
	if p.OtherID == v.B.ID {
		recipient = &v.B
	}
	if recipient.ID != p.OtherID {
		return ErrStale
	}
	for _, c := range b.Cards {
		if c.Source == introSource+"/"+v.ID && (c.Status == "sending" || c.Status == "linking") {
			return errors.New("Wait for the current delivery before changing permissions.")
		}
	}
	makeDraft := func(a *introParty, other introParty, ask bool) error {
		account := s.Settings.Account
		if !s.Live {
			account = "Demo profile"
		} else if !profileRE.MatchString(account) {
			return errors.New("Pair LinkedIn to prepare private messages.")
		}
		body := "You both agreed to connect about " + v.Topic + ". Here’s " + other.Name + "’s profile — " + other.Profile + "\n\nI hope you find the conversation useful."
		title := "Introduce " + other.Name + " to " + a.Name
		reason := "You recorded permission from both contacts."
		if ask {
			body = "Would you be open to meeting someone who shares your interest in " + v.Topic + "? If you both agree, may I share your LinkedIn profile with them?"
			title = "Ask " + a.Name + " about an introduction"
			reason = "This asks for permission to share a LinkedIn profile."
		}
		c := Card{Account: account, Kind: "message", Source: introSource + "/" + v.ID, Profile: a.Profile, URL: a.Profile, Name: a.Name, Body: body, Title: title, Target: title + " · " + v.Topic, Reason: reason}
		if err := c.validate(); err != nil {
			return err
		}
		if err := b.socialCheck(c); err != nil {
			return err
		}
		if err := b.add(c, now); err != nil {
			return err
		}
		key := b.Cards[len(b.Cards)-1].ID
		if ask {
			a.Ask = key
		} else {
			a.Introduction = key
		}
		return nil
	}
	switch method {
	case "relationsAsk":
		if recipient.Ask != "" || recipient.Yes > 0 {
			return ErrStale
		}
		if err := makeDraft(recipient, introParty{}, true); err != nil {
			return err
		}
	case "relationsConsent":
		if p.Allow {
			if recipient.Yes != 0 {
				return ErrStale
			}
			recipient.Yes = now.UnixMilli()
		} else {
			recipient.Yes = 0
		}
	case "relationsDecline":
		v.Declined = true
		v.A.Yes, v.B.Yes = 0, 0
	case "relationsJoin":
		if !introYes(v.A.Yes, now) || !introYes(v.B.Yes, now) {
			return errors.New("First record each person’s permission to share their profile.")
		}
		if v.A.Introduction != "" || v.B.Introduction != "" {
			return errors.New("These introductions were already prepared. Check Activity before repeating an action.")
		}
		if err := makeDraft(&v.A, v.B, false); err != nil {
			return err
		}
		if err := makeDraft(&v.B, v.A, false); err != nil {
			return err
		}
	default:
		return ErrStale
	}
	// The revision must advance even when two clicks have the same wall-clock time.
	v.Touched = now.UnixMilli()
	v.Rev++
	b.Relations.Pairs[v.ID] = v
	return nil
}
