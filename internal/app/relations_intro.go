package app

import (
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
	_ = b
	return v.A.ID != "" || v.B.ID != ""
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
	_ = b
	_ = c
	_ = now
	return nil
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
		if i < 0 || j < 0 || i == j {
			return ErrStale
		}
		v := newPair(b.People[i], b.People[j], topic)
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
	if v.ID == "" {
		return ErrStale
	}
	recipient := &v.A
	if p.OtherID == v.B.ID {
		recipient = &v.B
	}
	if recipient.ID != p.OtherID {
		return ErrStale
	}
	makeDraft := func(a *introParty, other introParty, ask bool) error {
		account := s.Settings.Account
		if !s.Live {
			account = "Demo profile"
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
		if err := makeDraft(recipient, introParty{}, true); err != nil {
			return err
		}
	case "relationsConsent":
		if p.Allow {
			recipient.Yes = now.UnixMilli()
		} else {
			recipient.Yes = 0
		}
	case "relationsDecline":
		v.Declined = true
		v.A.Yes, v.B.Yes = 0, 0
	case "relationsJoin":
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
