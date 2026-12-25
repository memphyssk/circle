package app

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"
)

// A button is an ephemeral capability for one exact preview, never a card
// identifier or arbitrary operation supplied by a chat participant.
type tgRef struct {
	id, hash, day, adjust string
	rev                   int
	message               int64
	until                 time.Time
}
type telegramPermit struct {
	session *telegramSession
	ref     tgRef
}

func tgReviewable(c Card, today string) bool {
	if c.ID == "" || c.Day != today || c.Status != "review" || c.Publish != nil {
		return false
	}
	if c.Kind == "discussion" {
		return c.validateDiscussion() == nil
	}
	if !phoneKind(c) {
		return false
	}
	switch c.Network {
	case "", "x":
		return true
	case "threads":
		return c.Kind == "post" && c.validateThreads() == nil
	}
	return false
}

func (s *telegramSession) currentLocked(ref tgRef) *Card {
	a := s.a
	if !s.activeLocked() || !a.now().Before(ref.until) || ref.day != day(a.now()) {
		return nil
	}
	c := a.st.Real.card(ref.id)
	if c == nil || c.Kind == "discussion" && a.st.Real.discussionFor(*c, a.now()) == nil || c.Rev != ref.rev || !tgReviewable(*c, ref.day) || c.hash() != ref.hash {
		return nil
	}
	return c
}

// Recheck under the same mutex as Handle's durable commit. A Mac edit, pause,
// revocation or changed workspace racing a callback must always win.
func (a *Engine) okTelegram(method string, p Params) bool {
	t := p.telegram
	if t.session == nil || t.session.a != a || p.ID != t.ref.id || p.Rev != t.ref.rev || !p.Live || p.phone != nil {
		return false
	}
	switch method {
	case "approve", "deny":
		if t.ref.adjust != "" {
			return false
		}
	case "revise":
		if t.ref.adjust != method {
			return false
		}
	default:
		return false
	}
	return t.session.currentLocked(t.ref) != nil
}

func (s *telegramSession) update(u tgUpdate) error {
	if m := u.Message; m != nil {
		if !m.private(m.From) || m.Text == "" && m.Voice == nil {
			return nil
		}
		if s.owner == 0 {
			return s.pair(*m)
		}
		if m.From.ID != s.owner || m.Date <= 0 || time.Unix(m.Date, 0).Before(s.a.now().Add(-5*time.Minute)) {
			return nil
		}
		if strings.HasPrefix(m.Text, "/start ") {
			return nil
		} // A previously consumed pairing update.
		switch m.Text {
		case "/today", "/start":
			return s.digest(true)
		case "/next", "/review":
			return s.preview()
		case "/cancel":
			if s.waiting != nil {
				return s.revisionResult(true)
			}
			s.prompt = nil
			return s.say("Adjustment canceled. Use /next for a new preview.")
		}
		if ref := s.prompt; ref != nil && m.Reply != nil && m.Reply.ID == ref.message && m.Reply.From.ID == s.bot && len(m.Reply.Forward) == 0 && !strings.HasPrefix(m.Text, "/") {
			direction := m.Text
			if m.Voice != nil {
				var err error
				direction, err = s.voiceDirection(*ref, *m.Voice)
				if errors.Is(err, ErrStale) {
					s.prompt = nil
					return s.stale()
				}
				if err != nil {
					return s.say(err.Error())
				}
			}
			return s.apply(*ref, ref.adjust, direction)
		}
		return s.say("Use /today for a summary, /next for a full preview, or /cancel to cancel an adjustment. Approve can send immediately. Manage this chat in Circle on your Mac.")
	}
	cb := u.Callback
	if cb == nil || s.owner <= 0 || cb.From.ID != s.owner || !cb.Message.private(cb.From) || cb.Message.From.ID != s.bot || cb.ID == "" {
		return nil
	}
	// Clear the Telegram spinner. This acknowledgement never confirms a send.
	_ = s.api.call(s.ctx, "answerCallbackQuery", Object{"callback_query_id": cb.ID}, nil, nil)
	if cb.Data == "next" {
		return s.preview()
	}
	action, key, ok := strings.Cut(cb.Data, ":")
	ref, found := s.previews[key]
	if !ok || !found || cb.Message.ID != ref.message {
		return s.stale()
	}
	if s.waiting != nil {
		return s.revisionResult(true)
	}
	switch action {
	case "approve", "deny":
		return s.apply(ref, action, "")
	case "adjust":
		a := s.a
		a.mu.Lock()
		c := s.currentLocked(ref)
		if c == nil {
			a.mu.Unlock()
			return s.stale()
		}
		prompt := "Tell me what to change. You can ask for a different tone, angle, format or platform."
		ref.adjust = "revise"
		if tgVoiceKey(a.st.Settings) != "" {
			prompt += " Reply with text or a voice note up to 90 seconds. Voice uses your OpenAI API project."
		} else {
			prompt += " Type a reply or use keyboard dictation."
		}
		a.mu.Unlock()
		message, err := s.send(s.owner, prompt+" The result will return for review. Use /cancel to stop.", Object{"force_reply": true}, nil)
		if err == nil {
			s.forget(ref.id)
			ref.message = message
			s.prompt = &ref
		}
		return err
	}
	return nil
}

func (s *telegramSession) stale() error {
	return s.say("This preview has changed or expired. Open /next for a current card.")
}

func (s *telegramSession) apply(ref tgRef, method, text string) error {
	a := s.a
	a.mu.Lock()
	c := s.currentLocked(ref)
	if c == nil {
		a.mu.Unlock()
		s.forget(ref.id)
		return s.stale()
	}
	handoff := method == "approve" && c.Kind == "discussion"
	p := Params{Live: true, ID: ref.id, Rev: ref.rev, telegram: &telegramPermit{s, ref}}
	if method == "revise" {
		p.Feedback = strings.TrimSpace(text)
	}
	a.mu.Unlock()
	if method == "revise" && (p.Feedback == "" || len([]rune(p.Feedback)) > 1500) {
		return s.say("Reply to the same prompt with up to 1,500 characters.")
	}
	if _, err := a.Handle(method, p); err != nil {
		if errors.Is(err, ErrStale) {
			s.forget(ref.id)
			return s.stale()
		}
		if method == "revise" {
			return s.say("I couldn’t start that revision. Your draft is unchanged. Reply to the same prompt to try again, or use /cancel.")
		}
		return s.say("Circle couldn’t apply that change. Check the card and account status on your Mac.")
	}
	s.forget(ref.id)
	if method == "revise" {
		s.waiting = &ref
		return s.revisionResult(true)
	}
	if handoff {
		a.mu.Lock()
		approved := a.st.Real.card(ref.id)
		if !s.activeLocked() || approved == nil || approved.Status != "handoff" || approved.Rev != ref.rev+1 || a.st.Real.discussionFor(*approved, a.now()) == nil {
			a.mu.Unlock()
			return s.stale()
		}
		url, body := approved.URL, approved.Body
		a.mu.Unlock()
		if err := s.say("Approved for manual posting. Copy the next message and post it yourself here.\n" + url); err != nil {
			return err
		}
		if _, err := s.sendMessage(s.owner, body, nil, nil, false); err != nil {
			return err
		}
		method = "handoff"
	}
	return s.afterDecision(method)
}
func (s *telegramSession) forget(cardID string) {
	for k, v := range s.previews {
		if v.id == cardID {
			delete(s.previews, k)
		}
	}
	if s.prompt != nil && s.prompt.id == cardID {
		s.prompt = nil
	}
}

func (s *telegramSession) preview() error {
	if s.waiting != nil {
		return s.revisionResult(true)
	}
	s.prompt = nil
	q := s.queue()
	if err := s.previewCard(q, "", ""); err != nil {
		return err
	}
	// An on-demand preview after today's start time already opened review.
	if len(q.cards) > 0 && !q.quiet && !q.briefed && q.now.Format("15:04") >= q.start {
		for _, c := range q.cards {
			s.announced[c.ID] = c.Rev
		}
		return s.markBriefed(day(q.now))
	}
	return nil
}

func (s *telegramSession) previewCard(q tgQueue, focus, note string) error {
	cards := q.cards
	if len(cards) == 0 {
		return s.say(q.summary())
	}
	n := 0
	if focus != "" {
		n = -1
		for i, c := range cards {
			if c.ID == focus {
				n = i
				break
			}
		}
		if n < 0 {
			return s.stale()
		}
	} else {
		for i, c := range cards {
			if c.ID == s.position {
				n = (i + 1) % len(cards)
				break
			}
		}
	}
	c := cards[n]
	now := q.now
	ref := tgRef{id: c.ID, hash: c.hash(), day: c.Day, rev: c.Rev, until: now.Add(30 * time.Minute)}
	text := tgPreview(c, n+1, len(cards), now.Location())
	if note != "" {
		text = note + "\n\n" + text
	}
	parts := tgSplit(text)
	if len(c.Image) > 0 {
		if _, err := s.send(s.owner, "", nil, c.Image); err != nil {
			return err
		}
	}
	key := id()
	for i, part := range parts {
		var markup Object
		if i == len(parts)-1 {
			markup = tgKeys([]Object{tgButton("Approve", "approve:"+key), tgButton("Adjust", "adjust:"+key), tgButton("Deny", "deny:"+key)}, []Object{tgButton("Next", "next")})
		}
		if len(parts) > 1 {
			part = fmt.Sprintf("Part %d of %d\n", i+1, len(parts)) + part
		}
		message, err := s.send(s.owner, part, markup, nil)
		if err != nil {
			return err
		}
		ref.message = message
	}
	for k, v := range s.previews {
		if v.id == c.ID || !now.Before(v.until) {
			delete(s.previews, k)
		}
	}
	if s.announced == nil {
		s.announced = map[string]int{}
	}
	s.announced[c.ID] = c.Rev
	s.nextDigest = now.Add(90 * time.Second)
	s.previews[key] = ref
	s.position = c.ID
	return nil
}

func tgPreview(c Card, n, total int, loc *time.Location) string {
	c = c.reviewCopy()
	if c.Kind == "discussion" {
		return fmt.Sprintf("%s · Discussion · %d of %d\nManual posting · version %d\n%s\n%s\n%s\n\n%s\n\nApproval gives you a copyable reply. You post it yourself.", c.Name, n, total, c.Rev, c.Title, c.Target, c.URL, c.Body)
	}
	label := map[string]string{"linkedin": "LinkedIn", "x": "X", "threads": "Threads", "gmail": "Gmail"}[c.channel()]
	when := "On approval"
	if c.At > 0 {
		when = time.UnixMilli(c.At).In(loc).Format("Mon 2 Jan · 15:04 MST")
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s · %s · %d of %d\n%s · version %d\nFrom · %s", label, c.Kind, n, total, when, c.Rev, c.Account)
	field := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&text, "\n%s · %s", label, value)
		}
	}
	if c.Kind == "email" {
		if c.Mail != nil {
			field("Reply to", c.Mail.From)
			field("Subject", c.Mail.Subject)
		} else {
			field("To", c.Name)
			field("Subject", c.Title)
		}
	} else if c.Network == "threads" {
		field("Profile", c.Name)
	} else if c.Kind != "post" {
		field("To", c.Name)
		field("Profile", c.Profile)
		if c.URL != c.Profile {
			field("Original", c.URL)
		}
		if c.Kind == "comment" || c.Kind == "reply" || c.Kind == "reaction" {
			field("Context", c.Target)
		}
	}
	fmt.Fprintf(&text, "\n\n%s", c.Body)
	for i, t := range c.Thread {
		fmt.Fprintf(&text, "\n\nPost %d\n%s", i+2, t)
	}
	if r := c.Referral; r != nil && (c.Kind == "comment" || c.Kind == "reply") {
		text.WriteByte('\n')
		field("Recommending", "@"+r.Name)
		field("Why", r.Why)
		field("Tag profile", r.Profile)
		if r.Source != r.Profile {
			field("Public source", r.Source)
		}
	}
	field("Tag", c.MentionName)
	field("Tag profile", c.MentionURL)
	field("Image description", c.Alt)
	field("Follow-up comment", c.Comment)
	return text.String()
}

// Leave room for the part number, preserve every rune, and put the approval
// buttons on the last part only. Untrusted text never uses a Telegram parse mode.
func tgSplit(text string) []string {
	var result []string
	start, size := 0, 0
	for i, r := range text {
		n := utf16.RuneLen(r)
		if size+n > 3900 {
			result = append(result, text[start:i])
			start, size = i, 0
		}
		size += n
	}
	return append(result, text[start:])
}
