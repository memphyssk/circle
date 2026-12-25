package app

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/art"
)

type amplifyPlan struct {
	refs    []amplifySource
	binding *amplifyBinding
}

func (b *Board) amplifyPlan(input amplifyParams, network, owner string, now time.Time) (amplifyPlan, error) {
	var plan amplifyPlan
	mode, n := input.Mode, len(input.Sources)
	list := mode == "people" || mode == "roundup"
	if amplifyModes[mode] == "" || network != "" && network != "x" || n > 4 || n < 1 || list && (n < 2 || network != "") || !list && n != 1 || mode == "recommendation" && network != "" {
		return plan, errors.New("Choose one source, or two to four different authors for a LinkedIn list.")
	}
	refs := b.amplifySources(now)
	v := &amplifyBinding{Mode: mode, Owner: owner}
	plan.binding = v
	seen := map[string]bool{}
	var links []string
	for _, id := range input.Sources {
		var src amplifySource
		for _, item := range refs {
			if item.ID == id {
				src = item
				break
			}
		}
		if src.ID == "" || sameProfile(src.Profile, owner) || seen[ampPerson(src.Profile)] || (src.Kind == "comment") != (mode == "comment") || mode == "recommendation" && src.Network != "" {
			return plan, errors.New("Choose a current source from a different author for this format.")
		}
		if mode == "roundup" && src.At < now.Add(-7*24*time.Hour).UnixMilli() {
			return plan, errors.New("Roundups use only the last seven days.")
		}
		seen[ampPerson(src.Profile)] = true
		plan.refs = append(plan.refs, src)
		v.Sources = append(v.Sources, src.ID)
		v.Profiles = append(v.Profiles, src.Profile)
		v.Credit = append(v.Credit, src.Name)
		links = append(links, src.Name+"\n"+src.URL)
	}
	v.Links = strings.Join(links, "\n\n")
	if network == "x" {
		v.Links = plan.refs[0].URL
	}
	if ampRequires(mode) {
		v.Permission = ampPermission(v.Sources[0], mode, owner)
	}
	return plan, nil
}
func (p amplifyPlan) writePost(input amplifyParams, network string, giphyOnly bool) (Card, error) {
	v := p.binding
	src := p.refs[0]
	c := Card{Kind: "post", Network: network, Source: "Amplify", Name: "Your LinkedIn profile", Account: v.Owner, URL: src.URL, Comment: v.Links, Amplify: v}
	if network == "x" {
		c.Name = "Your X account"
	}
	c.Title = amplifyModes[v.Mode] + " · " + strings.Join(v.Credit, ", ")
	c.Reason = "The first reply links to the original work."
	c.Target = p.context()
	angle := strings.TrimSpace(input.Angle)
	if len([]rune(angle)) > 1100 || !ampSafe(angle) {
		return c, errors.New("Keep the public perspective under 1,100 characters without links, contact details or private information.")
	}
	lines := []string{}
	for _, r := range p.refs {
		topic := r.Topic
		if topic == "" {
			topic = "a question worth discussing"
		}
		lines = append(lines, "• "+r.Name+" on "+topic)
	}
	joke, tag := "Meet the expert.", "No slide deck required."
	switch v.Mode {
	case "people", "roundup":
		lead := "People I’d follow for a different perspective"
		if v.Mode == "roundup" {
			lead = "Writing worth revisiting this week"
			joke, tag = "Seven days.", "Twelve new tabs."
		}
		c.Body = lead + "\n\n" + strings.Join(lines, "\n")
		if angle == "" {
			angle = "Which of these arguments would you challenge first?"
		}
	case "product":
		product := strings.TrimSpace(input.Product)
		if utf8.RuneCountInString(product) < 2 || len([]rune(product)) > 90 || !strings.Contains(src.Text, product) || !ampSafe(product) {
			return c, errors.New("Use the exact product name from the public post.")
		}
		c.Body = "I’d take a closer look at " + product + " after reading " + src.Name + "’s post."
		if angle == "" {
			angle = "What gets easier on the second day, once the demo is over?"
		}
		joke, tag = "Perfect demo.", "Real users pending."
	case "spotlight":
		topic := src.Topic
		if topic == "" {
			topic = "a point worth discussing"
		}
		c.Body = "Worth reading today. " + src.Name + " on " + topic + "."
		if angle == "" {
			angle = "What would you change about the way your team works after reading this?"
		}
	case "quote", "comment":
		quote := strings.TrimSpace(input.Quote)
		if len([]rune(quote)) < 8 || len([]rune(quote)) > 300 || !strings.Contains(src.Text, quote) || !strings.Contains(authorWords(src.Text), quote) || !ampSafe(quote) {
			return c, errors.New("Choose 8–300 consecutive characters in the author’s own words. Exclude nested quotes, links and contact details.")
		}
		if len([]rune(angle)) < 15 {
			return c, errors.New("Add your own perspective on the quotation.")
		}
		v.Quote = quote
		lead := src.Name + " wrote"
		if v.Mode == "comment" {
			lead = "A comment from " + src.Name + " deserves its own discussion"
		}
		c.Body = lead + "\n\n“" + quote + "”"
		joke, tag = "One comment.", "Three new meetings."
	default:
		return c, ErrStale
	}
	c.Body += "\n\n" + angle
	if giphyOnly {
		c.awaitGiphy()
		return c, c.validate()
	}
	c.Image = art.Render(joke, tag)
	c.Alt = art.Alt(joke, tag)
	return c, c.validate()
}
func (p amplifyPlan) context() string {
	parts := []string{}
	for _, src := range p.refs {
		parts = append(parts, src.Name+"\n"+clip(authorWords(src.Text), 530))
	}
	return strings.Join(parts, "\n\n")
}
func (a *Engine) amplifyCommand(method string, p Params) (any, error) {
	now := a.now()
	live, cfg := a.st.Live, a.st.Settings
	owner := ampOwner(cfg, live, p.Network)
	if owner == "" {
		return nil, errors.New("Pair the destination account in Settings first.")
	}
	input := p.Amplify
	plan, err := a.st.board().amplifyPlan(input, p.Network, owner, now)
	if err != nil {
		return nil, err
	}
	v, src := plan.binding, plan.refs[0]
	for _, ref := range plan.refs {
		if live && (sameProfile(cfg.Account, ref.Profile) || sameProfile(cfg.XAccount, ref.Profile)) {
			return nil, ErrStale
		}
	}
	if method == "amplifyWrite" {
		p.Kind = "amplify"
		pair, err := a.perspectives(p, a.writer(cfg))
		return pair.Counterpoint, err
	}
	var result any
	err = a.mutate(func(s *State, b *Board) error {
		h := &b.Amplify
		if method == "amplifyConsent" {
			if v.Permission == "" || p.Kind != "granted" && p.Kind != "declined" {
				return ErrStale
			}
			switch input.How {
			case "LinkedIn", "Email", "In person", "Other":
			default:
				return errors.New("Select how permission was confirmed.")
			}
			if h.Decisions == nil {
				h.Decisions = map[string]amplifyDecision{}
			}
			h.Decisions[v.Permission] = amplifyDecision{p.Kind, input.How, now.UnixMilli()}
			for i, c := range b.Cards {
				if c.Amplify == nil || c.Amplify.Owner != owner {
					continue
				}
				for _, key := range c.Amplify.Sources {
					if key != src.ID || !c.Amplify.Request && p.Kind == "granted" {
						continue
					}
					if c.Status == "review" || c.Status == "approved" {
						b.Cards[i].Status = "closed"
						b.Cards[i].ApprovedHash = ""
						b.Cards[i].Rev++
						b.Cards[i].Result = "Permission changed."
					}
				}
			}
			b.log(now, "Permission "+p.Kind, amplifyModes[input.Mode]+" · "+src.Name, src.URL)
			return nil
		}
		if s.Paused {
			return errors.New("Resume the agent first.")
		}
		var card Card
		switch method {
		case "amplifyAsk":
			if v.Permission == "" || !src.CanAsk || p.Network != "" {
				return ErrStale
			}
			v.Request = true
			v.Links = src.URL
			action := "quote a short passage from your post in a public LinkedIn post, with your name and a link to the original"
			if v.Mode == "comment" {
				action = "quote your comment in a standalone public LinkedIn post, credit you by name and link to it"
			}
			if v.Mode == "recommendation" {
				action = "write a public LinkedIn recommendation about our work together"
			}
			v.RequestText = action + "?"
			body := "Hi " + src.Name + ", may I " + action + "?\n\n" + src.URL
			card = Card{Kind: "message", Name: src.Name, Account: owner, Title: "Ask " + src.Name + " for permission", Reason: "Permission request for the selected work.", Profile: src.Profile, URL: src.Profile, Target: src.Text, Source: "Amplify", Body: body, Amplify: v}
			if err := b.socialCheck(card); err != nil {
				return err
			}
		case "amplifyRecommend":
			if v.Mode != "recommendation" || h.Decisions[v.Permission].Status != "granted" || src.Cooldown != 0 {
				return errors.New("This recommendation needs permission from the author.")
			}
			for _, m := range []string{"comment", "quote"} {
				if h.Decisions[ampPermission(src.ID, m, owner)].Status == "declined" {
					return errors.New("The author declined permission.")
				}
			}
			first, outcome := strings.TrimSpace(input.Experience), strings.TrimSpace(input.Outcome)
			for _, x := range []string{first, outcome} {
				if !ampSafe(x) || len([]rune(x)) < 20 || len([]rune(x)) > 600 {
					return errors.New("Describe a shared project and the outcome in 20–600 characters each.")
				}
			}
			if first == outcome {
				return errors.New("Describe the actual outcome separately.")
			}
			result = "I recommend " + src.Name + " based on our work together.\n\n" + first + "\n\n" + outcome
			return nil
		case "amplifyDraft":
			var e error
			card, e = plan.writePost(input, p.Network, a.giphyOnly)
			if e != nil {
				return e
			}
			if b.repeatedPost(card, now) {
				return errors.New("This repeats a recent post. Try another angle.")
			}
		default:
			return ErrStale
		}
		if e := card.validate(); e != nil {
			return e
		}
		if e := b.allowedAmplify(card, now); e != nil {
			return e
		}
		if e := b.add(card, now); e != nil {
			return e
		}
		result = b.Cards[len(b.Cards)-1].ID
		b.log(now, "Ready for review", card.Title, src.URL)
		return nil
	})
	return result, err
}

func (a *Engine) amplifyOffers(view any) []offer {
	data, _ := view.(Object)
	refs, _ := data["Sources"].([]amplifySource)
	people := map[string]string{}
	for _, p := range a.st.board().People {
		for _, pr := range []string{p.Profile, p.XProfile} {
			if pr != "" {
				people[ampPerson(pr)] = p.ID
			}
		}
	}
	var offers []offer
	seen := map[string]bool{}
	for _, src := range refs {
		key := ampPerson(src.Profile)
		if seen[key] || src.Cooldown != 0 {
			continue
		}
		blocked := false
		for _, d := range src.Decisions {
			if d.Status == "declined" {
				blocked = true
			}
		}
		if blocked {
			continue
		}
		score := 49
		topic := src.Topic
		if topic == "" {
			topic = "their latest public writing"
		} else {
			score += 6
		}
		title, why := "Spotlight "+src.Name, "Add your perspective on "+topic+"."
		if src.Kind == "comment" {
			title = "Build on " + src.Name + "’s comment"
			why = "Ask permission to quote the author in a separate post."
			score += 5
		}
		if src.At > a.now().Add(-72*time.Hour).UnixMilli() {
			score += 9
		}
		offers = append(offers, offer{ID: "amplify-" + src.ID, PersonID: people[key], URL: src.URL, Score: score, Title: title, Why: why, Label: "Open Amplify", At: src.At})
		seen[key] = true
		if len(offers) == 8 {
			break
		}
	}
	return offers
}
