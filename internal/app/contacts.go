package app

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Keep each original identity and its private notes when a person spans
// channels. The older fields allow lossless splitting of 0.2 workspaces.
type ContactOrigins struct {
	MailID, MailName, MailNote, ProfileNote string
	MailTouch, ProfileTouch                 int64
	Parts                                   map[string]contactOrigin
}
type contactOrigin struct {
	ID, Name, Note string
	Touch          int64
	Star           bool
}

var contactChannels = []string{"linkedin", "x", "email"}

func channelValue(p Person, channel string) string {
	switch channel {
	case "linkedin":
		return p.Profile
	case "x":
		return p.XProfile
	case "email":
		return p.Email
	}
	return ""
}

func joinedOriginNotes(parts map[string]contactOrigin) string {
	var note string
	for _, channel := range contactChannels {
		note = joinedNotes(note, parts[channel].Note)
	}
	return note
}

// Resolve each channel from the current profile fields. A display name never
// matches two records. Only a manually confirmed merge joins identities.
func (b *Board) contactParts(p Person) map[string]contactOrigin {
	parts := map[string]contactOrigin{}
	first := ""
	src := p.LinkedOrigin
	for _, channel := range contactChannels {
		value := channelValue(p, channel)
		if value == "" {
			continue
		}
		part := contactOrigin{Name: p.Name}
		if first == "" {
			first = channel
			part.ID, part.Note, part.Star = p.ID, p.Note, p.Star
		}
		if src != nil {
			if saved, ok := src.Parts[channel]; ok {
				part = saved
			} else if src.Parts == nil && p.Profile != "" && p.Email != "" {
				switch channel {
				case "email":
					part = contactOrigin{ID: src.MailID, Name: src.MailName, Note: src.MailNote, Touch: src.MailTouch}
				case "linkedin":
					part.Note, part.Touch = src.ProfileNote, src.ProfileTouch
				}
			}
		}
		if channel == first {
			part.ID, part.Name = p.ID, p.Name
		} else if part.ID == "" || b.contactIndex(part.ID) >= 0 {
			part.ID = id()
		}
		if part.Name == "" {
			part.Name = p.Name
		}
		if channel == "email" {
			part.Touch = max(part.Touch, b.Last[touchKey("", value)])
		} else {
			part.Touch = max(part.Touch, b.Last[touchKey(value, "")])
		}
		parts[channel] = part
	}
	if first == "" {
		return parts
	}
	// Keep later manual edits on the primary identity without resurrecting
	// deleted notes or copying a combined note to multiple people.
	noteChanged := joinedOriginNotes(parts) != p.Note
	var last int64
	for channel, part := range parts {
		last = max(last, part.Touch)
		if noteChanged {
			part.Note = ""
			parts[channel] = part
		}
	}
	part := parts[first]
	if noteChanged {
		part.Note = p.Note
	}
	if p.LastTouch > last {
		part.Touch = p.LastTouch
	}
	parts[first] = part
	return parts
}

// Compose exactly the selected channels and carry their own visit history,
// follow direction and LinkedIn-only reconnection settings with them.
func assembleContact(base Person, parts map[string]contactOrigin) Person {
	result := Person{Muted: base.Muted, Star: base.Star, Note: joinedOriginNotes(parts)}
	for _, channel := range contactChannels {
		part, ok := parts[channel]
		if !ok {
			continue
		}
		if result.ID == "" {
			result.ID, result.Name = part.ID, part.Name
		}
		result.LastTouch = max(result.LastTouch, part.Touch)
		switch channel {
		case "linkedin":
			result.Export = base.Export
			result.Profile, result.Checked, result.LastTag, result.Cadence = base.Profile, base.Checked, base.LastTag, base.Cadence
		case "x":
			result.XProfile, result.XChecked = base.XProfile, base.XChecked
			result.Following, result.Follower = base.Following, base.Follower
		case "email":
			result.Email = base.Email
		}
	}
	if len(parts) > 1 {
		result.LinkedOrigin = &ContactOrigins{Parts: parts}
	}
	return result
}

func contactMatchesRequest(p Params, saved Person) bool {
	// The UI binds every identifier, including blanks. Older requests supplied
	// only the channels they knew about.
	all := p.Kind == "verified"
	return (!all && p.Profile == "" || p.Profile == saved.Profile) &&
		(!all && p.XProfile == "" || p.XProfile == saved.XProfile) &&
		(!all && p.Email == "" || p.Email == saved.Email)
}

const reconnectSource = "Reconnect reminder"

func (b *Board) contactIndex(key string) int {
	if key != "" {
		for i := range b.People {
			if b.People[i].ID == key {
				return i
			}
		}
	}
	return -1
}

func sameProfile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if strings.HasPrefix(a, "https://x.com/") && strings.HasPrefix(b, "https://x.com/") {
		k := normalizeXProfile(a)
		return k != "" && k == normalizeXProfile(b)
	}
	k := mentionKey(a)
	return k != "" && k == mentionKey(b)
}

// A device-local mute applies across all linked identities. Display names alone
// must never move a decision from one person to another.
func (b *Board) isMuted(profile, email string) bool {
	for _, p := range b.People {
		if p.Muted && (sameProfile(p.Profile, profile) || sameProfile(p.XProfile, profile) || email != "" && strings.EqualFold(p.Email, email)) {
			return true
		}
	}
	return false
}
func cardEmail(c Card) string {
	if c.Kind != "email" {
		return ""
	}
	if c.Mail != nil {
		return c.Mail.From
	}
	return c.Name
}
func cardMatches(c Card, p Person) bool {
	if c.Network == "x" {
		return sameProfile(p.XProfile, c.Profile)
	}
	if c.Kind == "email" {
		return p.Email != "" && strings.EqualFold(p.Email, cardEmail(c))
	}
	return sameProfile(p.Profile, c.MentionURL) || sameProfile(p.Profile, c.Profile) ||
		((c.Kind == "message" || c.Kind == "invitation") && sameProfile(p.Profile, c.URL))
}

func (b *Board) invalidateContact(p Person, now time.Time) error {
	return b.invalidateContacts(now, p)
}

func (b *Board) invalidateContacts(now time.Time, people ...Person) error {
	var pending []*Card
	for i := range b.Cards {
		c := &b.Cards[i]
		for _, p := range people {
			if !cardMatches(*c, p) && !c.refersTo(p) {
				continue
			}
			switch c.Status {
			case "sending", "linking":
				return errors.New("Wait for the current delivery to finish before changing this contact.")
			case "review", "approved":
				pending = append(pending, c)
			}
			break
		}
	}
	for _, c := range pending {
		// Never rewrite an approved recipient in place. Preserve completed receipts
		// and keep the daily slot counted. A removable tag can return for review.
		if c.Referral != nil {
			authorChanged := false
			for _, p := range people {
				authorChanged = authorChanged || cardMatches(*c, p)
			}
			if !authorChanged {
				c.removeReferral()
				continue
			}
		}
		c.Status, c.Result = "closed", "Contact changed. Prepare a fresh draft if needed."
		c.Rev++
		c.ApprovedHash, c.Approved, c.At, c.Expires = "", 0, 0, 0
		if c.Kind == "post" && c.MentionName != "" && c.MentionURL != "" {
			// Remove the generated invitation only when its entire wording is known.
			suffix := generatedInvitation(*c)
			if body, ok := strings.CutSuffix(c.Body, suffix); suffix != "" && ok && strings.TrimSpace(body) != "" && !strings.Contains(body, "@") {
				c.Body, c.MentionName, c.MentionURL, c.MentionQuestion, c.TagResearchKey = body, "", "", "", ""
				c.Status, c.Result = "review", ""
				c.Reason = "A contact changed. Circle removed the mention."
			}
		}
	}
	if len(pending) > 0 {
		b.log(now, "Contact changed", fmt.Sprintf("Cleared %d related drafts or approvals. Open Review for the remaining cards.", len(pending)), "")
	}
	return nil
}

func joinedNotes(profile, mail string) string {
	if profile == "" {
		return mail
	}
	if mail == "" || profile == mail {
		return profile
	}
	return profile + "\n\n" + mail
}

func (b *Board) contactAction(method string, p Params, now time.Time) error {
	i := b.contactIndex(p.ID)
	if i < 0 {
		return ErrStale
	}
	x := b.People[i]
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	switch method {
	case "merge":
		j := b.contactIndex(p.OtherID)
		if j < 0 || i == j {
			return ErrStale
		}
		y := b.People[j]
		left, right := b.contactParts(x), b.contactParts(y)
		if len(left) == 0 || len(right) == 0 {
			return errors.New("Choose contacts with separate identities.")
		}
		for channel, part := range right {
			if _, exists := left[channel]; exists {
				return errors.New("These contacts already have identities on the same network. Check their profiles first.")
			}
			left[channel] = part
		}
		both := x
		if y.Profile != "" {
			both.Export = y.Export
			both.Profile, both.Checked, both.LastTag, both.Cadence = y.Profile, y.Checked, y.LastTag, y.Cadence
		}
		if y.XProfile != "" {
			both.XProfile, both.XChecked, both.Following, both.Follower = y.XProfile, y.XChecked, y.Following, y.Follower
		}
		if y.Email != "" {
			both.Email = y.Email
		}
		if both.Profile != "" && mentionKey(both.Profile) == "" || both.XProfile != "" && normalizeXProfile(both.XProfile) != both.XProfile {
			return errors.New("Check the saved profile links before merging.")
		}
		if !contactMatchesRequest(p, both) {
			return ErrStale
		}
		if err := b.invalidateContacts(now, x, y); err != nil {
			return err
		}
		both.Star, both.Muted = x.Star || y.Star, x.Muted || y.Muted
		b.People[i] = assembleContact(both, left)
		b.People = append(b.People[:j], b.People[j+1:]...)
		b.log(now, "Contacts merged", "These identities are now linked. You can separate a channel in People.", "")
	case "split":
		if !contactMatchesRequest(p, x) {
			return ErrStale
		}
		parts := b.contactParts(x)
		channel := p.Network
		if channel == "" {
			channel = "email" // The 0.2 split command detached the email record.
			if x.Email == "" {
				channel = "x"
			}
		}
		target, ok := parts[channel]
		if !ok || len(parts) < 2 {
			return ErrStale
		}
		if err := b.invalidateContact(x, now); err != nil {
			return err
		}
		delete(parts, channel)
		kept := assembleContact(x, parts)
		separate := assembleContact(x, map[string]contactOrigin{channel: target})
		kept.Star = x.Star && (!p.Allow || p.Source == "both")
		separate.Star = x.Star && (p.Allow || p.Source == "both")
		for _, contact := range []Person{kept, separate} {
			if contact.Cadence > 0 {
				b.Last["cadence:"+contact.ID] = now.UnixMilli()
			}
		}
		b.People[i] = kept
		b.People = append(b.People, separate)
		b.log(now, "Contact split", "Review both entries in People. Each profile keeps its own history.", "")
	case "cadence":
		if !contactMatchesRequest(p, x) {
			return ErrStale
		}
		if p.Cadence != 0 && (p.Cadence < 7 || p.Cadence > 365 || mentionKey(x.Profile) == "") {
			return errors.New("Use a LinkedIn profile and an interval from 7 to 365 days, or choose Off.")
		}
		if p.Muted && !x.Muted {
			if err := b.invalidateContact(x, now); err != nil {
				return err
			}
		}
		if x.Cadence != p.Cadence {
			for i := range b.Cards {
				c := &b.Cards[i]
				if c.Source != reconnectSource || !cardMatches(*c, x) || c.Status != "review" && c.Status != "approved" {
					continue
				}
				c.Status, c.Result = "closed", "Reconnect schedule changed."
				c.Rev++
				c.ApprovedHash, c.Approved, c.At, c.Expires = "", 0, 0, 0
			}
			if p.Cadence == 0 {
				delete(b.Last, "declines:"+x.ID)
				delete(b.Last, "recent-checkin:"+x.ID)
				delete(b.Last, "cadence:"+x.ID)
			} else if x.Cadence == 0 && x.LastTouch == 0 {
				b.Last["cadence:"+x.ID] = now.UnixMilli()
			}
		}
		x.Cadence, x.Muted = p.Cadence, p.Muted
		b.People[i] = x
		b.log(now, "Contact preferences saved", "Updated outreach preferences in People.", "")
	default:
		return errors.New("Unknown contact action.")
	}
	return nil
}

func touchKey(profile, email string) string {
	if email != "" {
		return "touch:mail:" + digest([]byte(strings.ToLower(email)))
	}
	if strings.HasPrefix(profile, "https://x.com/") {
		return "touch:x:" + digest([]byte(normalizeXProfile(profile)))
	}
	return "touch:li:" + digest([]byte(mentionKey(profile)))
}

// Confirmed conversation actions count as touches. Viewing, tagging, liking
// and approving a draft do not. Mark each confirmation once, across restarts.
func (b *Board) recordTouches(now time.Time) {
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	for key, v := range b.Last {
		if strings.HasPrefix(key, "touch:card:") && day(time.UnixMilli(v).In(now.Location())) != day(now) {
			delete(b.Last, key)
		}
	}
	for _, c := range b.Cards {
		declined := c.Status == "denied" && c.Source == reconnectSource
		if (c.Status != "confirmed" && !declined) || c.ID == "" || c.Day != day(now) {
			continue
		}
		switch c.Kind {
		case "email", "comment", "reply", "message":
		default:
			continue
		}
		marker := "touch:card:" + c.ID
		if b.Last[marker] != 0 {
			continue
		}
		b.Last[marker] = now.UnixMilli()
		for i := range b.People {
			p := &b.People[i]
			if !cardMatches(c, *p) {
				continue
			}
			if declined {
				b.Last["declines:"+p.ID] = min(2, b.Last["declines:"+p.ID]+1)
				break
			}
			delete(b.Last, "declines:"+p.ID)
			delete(b.Last, "recent-checkin:"+p.ID)
			if c.Source == reconnectSource {
				b.Last["recent-checkin:"+p.ID] = now.UnixMilli()
			}
			p.LastTouch = max(p.LastTouch, now.UnixMilli())
			profile := p.Profile
			if c.Network == "x" {
				profile = p.XProfile
			}
			b.Last[touchKey(profile, cardEmail(c))] = now.UnixMilli()
			break
		}
	}
}

func (b *Board) reconnectDue(account string, now time.Time) {
	if mentionKey(account) == "" {
		return
	}
	if b.Last == nil {
		b.Last = map[string]int64{}
	}
	budget, remaining := 16, 2
	for _, c := range b.Cards {
		if c.Day == day(now) && c.pool() == generalPool && c.Kind != "post" {
			budget--
			if c.Source == reconnectSource {
				remaining--
			}
		}
	}
	if budget <= 0 || remaining <= 0 {
		return
	}
	type candidate struct {
		person Person
		due    time.Time
	}
	var due []candidate
	for _, p := range b.People {
		if p.Cadence < 7 || p.Cadence > 365 || p.Muted || p.Name == "" || mentionKey(p.Profile) == "" || sameProfile(p.Profile, account) {
			continue
		}
		note := strings.ToLower(p.Note)
		if signalWarning.MatchString(note) || strings.Contains(note, "do not contact") || strings.Contains(note, "deceased") || strings.Contains(note, "no outreach") {
			continue
		}
		base := max(p.LastTouch, b.Last["cadence:"+p.ID], b.Last["reconnect:"+p.ID])
		if base == 0 {
			b.Last["cadence:"+p.ID] = now.UnixMilli()
			continue
		}
		interval := p.Cadence
		// Repeated declines and check-ins without a later conversation
		// get an extra interval. A private inbox read is never implied.
		if b.Last["declines:"+p.ID] >= 2 || b.Last["recent-checkin:"+p.ID] > 0 {
			interval *= 2
		}
		next := time.UnixMilli(base).In(now.Location()).AddDate(0, 0, interval)
		if now.Before(next) {
			continue
		}
		skip := false
		for _, c := range b.Cards {
			if cardMatches(c, p) && (c.Day == day(now) || c.Status == "unknown" || c.Status == "partial" || c.Status == "sending" || c.Status == "linking") {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		due = append(due, candidate{p, next})
	}
	if len(due) == 0 {
		return
	}
	sort.SliceStable(due, func(i, j int) bool {
		if due[i].person.Star != due[j].person.Star {
			return due[i].person.Star
		}
		return due[i].due.Before(due[j].due)
	})
	// Use only recent, attributed public posts and curated topic labels here.
	// No scraped language, personal notes or email text goes into a message.
	own := map[string]bool{}
	others := map[string][]string{}
	labels := map[string]bool{}
	for _, v := range subjects {
		labels[v] = true
	}
	for _, o := range b.Items {
		if !o.Public || !postRE.MatchString(o.URL) || o.Kind != "post" && o.Kind != "own" {
			continue
		}
		when, err := time.Parse(time.RFC3339, o.Date)
		if err != nil || when.After(now) || now.Sub(when) > topicWindow {
			continue
		}
		for name := range topicFeatures(authorWords(o.Text)) {
			if !labels[name] {
				continue
			}
			if o.Kind == "own" && o.Profile == account {
				own[name] = true
			} else if o.Kind == "post" {
				others[o.Profile] = append(others[o.Profile], name)
			}
		}
	}
	n := 0
	for _, d := range due {
		p := d.person
		topic := ""
		for _, label := range others[p.Profile] {
			if own[label] && (topic == "" || label < topic) {
				topic = label
			}
		}
		c := Card{Kind: "message", Source: reconnectSource, Name: p.Name, Account: account, URL: p.Profile, Profile: p.Profile,
			Title: "Catch up with " + p.Name, Reason: fmt.Sprintf("Your %d-day check-in is due.", p.Cadence)}
		if topic != "" {
			c.Target = "Recent topic in both of your public posts · " + topic
			c.Body = "What’s changed in how you think about " + topic + " lately? I’d love to hear your take."
		} else {
			if strings.TrimSpace(p.Note) == "" {
				// An agent can choose a reason from attributed public evidence. Do
				// not manufacture a private check-in when no safe context exists.
				continue
			}
			note := strings.TrimSpace(p.Note)
			c.Target = "Personal check-in"
			c.Reason += " Contact context · " + clip(note, 120)
			c.Body = "What’s taking most of your attention these days? I’d love to catch up."
		}
		if b.socialCheck(c) != nil || b.add(c, now) != nil {
			continue
		}
		b.Last["reconnect:"+p.ID] = now.UnixMilli()
		n++
		if n >= min(remaining, budget) {
			break
		}
	}
	if n > 0 {
		b.log(now, "Reconnect suggestions", fmt.Sprintf("%d drafts ready for review.", n), "")
	}
}
