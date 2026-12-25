package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/editor"
)

// Revision is a draft-only operation. The interpreter describes changes, never
// an account, recipient, source URL or delivery action.
type directionWriter interface {
	Interpret(context.Context, string, string, string) (editor.Direction, error)
	Write(context.Context, editor.Brief) (editor.Draft, error)
	RewriteThread(context.Context, editor.Brief, []string) ([]string, error)
	Image(context.Context, editor.Draft) ([]byte, error)
}

func (a *Engine) revisionReady(p Params) error {
	b := a.st.board()
	c := b.card(p.ID)
	if c == nil || c.Rev != p.Rev || c.Day != day(a.now()) || c.Status != "review" || a.st.Paused || p.Live != a.st.Live || c.Body == "" {
		return ErrStale
	}
	if strings.TrimSpace(p.Feedback) == "" || utf8.RuneCountInString(p.Feedback) > 1500 || strings.ContainsRune(p.Feedback, 0) {
		return errors.New("Describe the change in up to 1,500 characters.")
	}
	if c.FormatID != "" {
		if it := b.formatItem(c.FormatID); it == nil || it.CardID != c.ID || it.Bound != formatSeal(*c) {
			return ErrStale
		}
		if !a.st.Live || !a.st.Settings.hasWriter() {
			return errors.New("Connect the writer to revise the full format package.")
		}
		if a.busy["formats"] {
			return errors.New("A format is already being prepared.")
		}
		return nil
	}
	if c.Kind == "discussion" {
		if b.discussionFor(*c, a.now()) == nil {
			return ErrStale
		}
		return nil
	}
	if p.phone != nil && (p.phone != a.Phone || !p.phone.valid()) {
		return ErrStale
	}
	return b.guardPackage(*c, a.now())
}

func revisionTime(c *Card, d editor.Direction, now time.Time) error {
	if d.Clock == "keep" {
		return nil
	}
	if c.Kind == "discussion" {
		return errors.New("Discussion replies are handed off to the site and cannot be scheduled.")
	}
	if d.Clock == "now" {
		c.At = 0
		return nil
	}
	clock, err := time.Parse("15:04", d.Clock)
	if err != nil {
		return errors.New("Use a local time today.")
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	if !at.After(now) || at.Format("15:04") != d.Clock {
		return errors.New("Choose a time later today or say “on approval”.")
	}
	c.At = at.UnixMilli()
	return nil
}

func (b *Board) originalEligible(c Card, now time.Time) bool {
	if c.FormatID != "" || c.Publish != nil && c.GiphyID == "" || c.Amplify != nil || c.Scout != nil || c.Idea != nil || c.Trip != nil || c.Memory != nil || c.Mail != nil {
		return false
	}
	switch c.Kind {
	case "discussion":
		return b.discussionFor(c, now) != nil
	case "comment":
		for i := len(b.Items) - 1; i >= 0; i-- {
			o := b.Items[i]
			if o.URL == c.URL {
				return o.Public && o.Text == c.Target && o.Kind == "post" && (c.EvidenceID == "" || o.ID == c.EvidenceID) && !b.isMuted(o.Profile, "")
			}
		}
	case "post":
		return !c.Manual
	}
	return false
}

func routeRevision(c *Card, d editor.Direction, cfg Config, live bool) error {
	if d.Destination == "keep" {
		return nil
	}
	if d.Destination == "linkedin" {
		d.Destination = ""
	}
	if d.Destination == c.Network && c.Kind == "post" {
		return nil
	}
	if c.Kind != "post" && c.Kind != "comment" && c.Kind != "discussion" {
		return errors.New("Private messages and replies stay with their original recipients.")
	}
	if c.Campaign != nil || c.FormatID != "" || c.Amplify != nil || c.Publish != nil && c.GiphyID == "" || c.Scout != nil {
		return errors.New("This package is tied to its source and channel. Ask for changes on the original channel.")
	}
	c.Network, c.Kind, c.Manual = d.Destination, "post", false
	c.Referral = nil
	c.TagResearchKey = ""
	c.MentionName, c.MentionURL, c.MentionQuestion, c.Profile, c.EvidenceID = "", "", "", "", ""
	c.Thread, c.ThreadReceipts, c.SourceReceipt = nil, nil, ""
	c.ArtRevision, c.ImageCue = 0, ""
	switch c.Network {
	case "":
		c.Account, c.Name = cfg.Account, "Your LinkedIn profile"
		if !live {
			c.Account = "Demo profile"
		}
		if c.URL != "" {
			c.Comment = "The original source\n" + c.URL
		}
	case "x":
		c.Account, c.Name = cfg.XAccount, "Your X account"
		if !live {
			c.Account = demoXAccount
		}
		if c.URL != "" && !editor.XSource(c.URL) {
			return errors.New("This source cannot be attached as an X reply.")
		}
		c.Comment = c.URL
	case "threads":
		if !live || !cfg.Threads.connected() {
			return errors.New("Connect Threads in Accounts to prepare this post.")
		}
		c.Account, c.Name = cfg.Threads.Profile.ID, "@"+cfg.Threads.Profile.Username
		c.Image, c.Alt, c.Comment = nil, "", ""
		c.GiphyID, c.GiphyQuery, c.Publish = "", "", nil
	default:
		return ErrStale
	}
	if c.Account == "" {
		return errors.New("Connect the destination account before adapting this post.")
	}
	return nil
}

func strippedMention(c Card) string {
	if c.Referral != nil {
		return c.Referral.BaseBody
	}
	if c.MentionName == "" {
		return c.Body
	}
	raw := strings.TrimSuffix(c.Body, generatedInvitation(c))
	return strings.TrimSpace(strings.ReplaceAll(raw, "@"+c.MentionName, c.MentionName))
}

func (b *Board) revisionBrief(c, old Card, cfg Config, feedback string, now time.Time) editor.Brief {
	voice := b
	if c.Network == "x" || c.Network == "threads" && b.XSamples != "" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
	}
	style := b.authorStyle(voice, c.Network, cfg.Style)
	if c.Kind == "post" {
		style = b.editorialStyle(voice, c.Network, c.Title, cfg.Style, now)
	}
	previous := strippedMention(old)
	if old.Kind == "discussion" || old.Kind == "comment" {
		if c.Kind == "post" {
			style = "Turn this public exchange into a standalone original take. Attribute no private experiences or statements to others. " + style
		}
	}
	if c.Kind == "discussion" {
		style = "Reply directly on " + c.Name + " in plain English, with a specific contribution. No links or promotion. Keep below 440 characters. " + style
	}
	if c.Idea != nil {
		previous = strings.TrimSpace(strings.TrimSuffix(previous, c.Idea.URL))
		style = outreachHint + " " + style
	}
	if c.Trip != nil {
		style = fmt.Sprintf("Preserve these exact meeting details: %s, %s, %s. ", c.Trip.Label, c.Trip.City, c.Trip.Place) + style
	}
	if c.Amplify != nil {
		previous = strings.TrimSpace(strings.TrimSuffix(previous, c.Amplify.Links))
		style = "Preserve all original credits, exact quotations and permission questions verbatim. " + style
	}
	if c.Kind == "invitation" {
		style = "This is a LinkedIn invitation. Fewer than 180 characters. " + style
	}
	kind := c.Kind
	if kind == "discussion" {
		kind = "comment"
	}
	brief := editor.Brief{Evidence: c.Findings, Recent: b.recentWriting(c), Network: c.Network, Kind: kind, Title: c.Title, Summary: c.Target, Source: c.Source, URL: c.URL, Previous: previous, Style: style, Feedback: feedback, Samples: strings.Split(voice.Samples, "\n\n")}
	if c.Kind == "comment" || c.Kind == "reply" {
		b.enrichReply(&brief, c, cfg)
		if !b.Research.Off && !b.isMuted(c.Profile, "") {
			if it := b.researchItem(c.ResearchKey); it != nil && it.Kind == "reply" && it.Status == "ready" && sameProfile(it.Profile, c.Profile) {
				brief.Background = it.personContext()
				if it.ActivityScope == activityScope(cfg) {
					brief.Activity = activityHints(b.linkedActivity(it.Activity, cfg, c.Profile), 16)
				}
			}
			brief.Background = append(brief.Background, b.recentPerson(c, now)...)
		}
	}
	if c.Kind == "post" && c.Network == "" && c.MentionURL != "" && !b.Research.Off && !b.isMuted(c.MentionURL, "") {
		brief.Tagged = true
		if it := b.researchItem(c.TagResearchKey); it != nil && it.Profile == c.MentionURL && it.ActivityScope == activityScope(cfg) {
			brief.Activity = activityHints(b.linkedActivity(it.Activity, cfg, c.MentionURL), 16)
		}
	}
	return brief
}

func reviseOffline(text, feedback string, adapt bool) (string, error) {
	req := strings.ToLower(feedback)
	switch {
	case strings.Contains(req, "no question") || strings.Contains(req, "remove the question"):
		if strings.HasSuffix(text, "?") {
			if i := strings.LastIndex(text, "\n\n"); i > 0 {
				return strings.TrimSpace(text[:i]), nil
			}
			if i := strings.LastIndexAny(text, ".!"); i > 0 {
				return strings.TrimSpace(text[:i+1]), nil
			}
		}
	case strings.Contains(req, "short") || strings.Contains(req, "concise"):
		if a, _, ok := strings.Cut(text, "\n\n"); ok {
			return strings.TrimSpace(a), nil
		}
		if a, _, ok := strings.Cut(text, ". "); ok {
			return strings.TrimSpace(a) + ".", nil
		}
	case strings.Contains(req, "one paragraph"):
		return strings.Join(strings.Fields(text), " "), nil
	case adapt:
		return text, nil
	}
	return "", errors.New("Connect a writer for this direction. Offline you can shorten, remove a closing question, or combine paragraphs.")
}

func (a *Engine) revise(ctx context.Context, p Params, w directionWriter) error {
	a.mu.Lock()
	if p.telegram != nil && !a.okTelegram("revise", p) {
		a.mu.Unlock()
		return ErrStale
	}
	if err := a.revisionReady(p); err != nil {
		a.mu.Unlock()
		return err
	}
	cfg, live, now := a.st.Settings, a.st.Live, a.now()
	b := a.st.board()
	old := *b.card(p.ID)
	p.Feedback = strings.TrimSpace(p.Feedback)
	if old.FormatID != "" {
		it := b.formatItem(old.FormatID)
		p.ID, p.Rev = it.ID, it.Rev
		_, err := a.rewriteFormat(p, now, a.writer(cfg))
		a.mu.Unlock()
		return err
	}
	signature := old.hash()
	if w == nil && live && cfg.hasWriter() {
		w = a.writer(cfg)
	}
	a.mu.Unlock()

	d := editor.LocalDirection(p.Feedback)
	if w != nil {
		var err error
		net := old.Network
		if old.Kind == "discussion" {
			net = "reddit"
			if old.Name == "Threads" {
				net = "threads"
			}
		}
		d, err = w.Interpret(ctx, p.Feedback, old.Kind, net)
		if err != nil {
			return err
		}
	}
	c := old
	if err := routeRevision(&c, d, cfg, live); err != nil {
		return err
	}
	changedDestination := c.Kind != old.Kind || c.Network != old.Network
	if err := revisionTime(&c, d, now); err != nil {
		return err
	}
	if d.Reaction != "keep" {
		if c.Kind != "reaction" {
			return errors.New("This proposal is not a LinkedIn reaction.")
		}
		c.Body = d.Reaction
	} else if c.Kind == "reaction" && d.Rewrite {
		return errors.New("Name a reaction such as Insightful or Celebrate.")
	}
	reply := c.referralTarget()
	if d.Mention != "keep" && !reply && (c.Kind != "post" || c.Network != "" || c.Amplify != nil) {
		return errors.New("Choose a public LinkedIn or X reply or an original LinkedIn post to tag a connection.")
	}
	if d.Artwork == "refresh" && (c.Kind != "post" || c.Network == "threads") {
		return errors.New("This destination supports text only.")
	}
	if d.Shape == "thread" && (c.Network != "x" || c.Kind != "post") {
		return errors.New("Specify an X post to turn into a thread.")
	}
	a.mu.Lock()
	if a.st.Live != live || a.st.Paused || changedDestination && !a.st.board().originalEligible(old, now) {
		a.mu.Unlock()
		return ErrStale
	}
	brief := a.st.board().revisionBrief(c, old, cfg, p.Feedback, now)
	if c.Kind == "post" && d.Mention != "keep" {
		brief.Tagged = false
		brief.Activity = nil
	}
	a.mu.Unlock()
	if a.giphyOnly && c.Kind == "post" && c.Network != "threads" && (changedDestination || d.Artwork == "refresh") {
		c.awaitGiphy()
	}
	regenerate := !a.giphyOnly && c.Kind == "post" && c.Network != "threads" && (len(c.Image) == 0 || d.Artwork == "refresh")
	rewrite := d.Rewrite || changedDestination || d.Shape != "keep"
	thread := c.Kind == "post" && c.Network == "x" && (d.Shape == "thread" || d.Shape == "keep" && len(c.Thread) > 0)
	var draft editor.Draft
	var err error
	if rewrite && thread {
		if w == nil {
			return errors.New("Connect a writer to restructure the complete X thread.")
		}
		parts, e := w.RewriteThread(ctx, brief, old.Thread)
		if e != nil {
			return e
		}
		if len(parts) < 2 || len(parts) > 5 {
			return errors.New("The revised X thread needs two to five entries.")
		}
		c.Body, c.Thread = parts[0], parts[1:]
	}
	if len(old.Thread) > 0 && !thread {
		brief.Previous = strings.Join(append([]string{brief.Previous}, old.Thread...), "\n\n")
	}
	if rewrite && !thread || regenerate {
		if w != nil {
			if thread {
				brief.Previous = c.Body
			}
			draft, err = w.Write(ctx, brief)
			if err != nil {
				return err
			}
		} else if rewrite && !thread {
			draft.Body, err = reviseOffline(brief.Previous, p.Feedback, changedDestination && old.Kind == "post")
			if err != nil {
				return err
			}
		}
	}
	if rewrite && !thread {
		c.Body = strings.TrimSpace(draft.Body)
		c.Thread = nil
		if c.Idea != nil {
			c.Body = strings.TrimSpace(strings.TrimSuffix(c.Body, c.Idea.URL)) + "\n\n" + c.Idea.URL
		}
		if c.Amplify != nil && c.Amplify.Request {
			c.Body += "\n\n" + c.Amplify.Links
		}
	}
	// Timing-only changes preserve the exact reviewed recommendation. A
	// rewrite can keep the same person only after checking the new fit.
	if reply && (d.Mention != "keep" || rewrite && old.Referral != nil) {
		if !rewrite {
			draft.Body = strippedMention(old)
		}
		c.Body, c.Referral = draft.Body, nil
		if d.Mention != "remove" {
			keep := old.Referral
			if d.Mention == "suggest" {
				keep = nil
			}
			c.Referral = a.suggestReferral(ctx, c, brief, cfg, w, &draft, nil, keep)
			c.Body = draft.Body
			if c.Referral == nil && d.Mention == "suggest" {
				return errors.New("No connection with a strong public example matched this request. The previous draft is unchanged.")
			}
		}
	}
	var invitation invitationDraft
	if !reply && d.Mention == "suggest" {
		c.Body = strippedMention(c)
		c.MentionName, c.MentionURL, c.MentionQuestion, c.TagResearchKey = "", "", "", ""
		planner, _ := w.(invitationWriter)
		var revised *editor.Draft
		invitation, revised, err = a.tailorInvitation(ctx, c, brief, cfg, planner, rewrite)
		if err != nil {
			return err
		}
		if revised != nil {
			draft = *revised
			c.Body = draft.Body
		}
	}
	if regenerate {
		c.ArtRevision++
		c.ImageCue = ""
		if w == nil {
			if d.Artwork == "refresh" {
				return errors.New("Connect a writer for a new visual direction.")
			}
			draft = editor.Local(brief)
		}
		if live && cfg.CloudImages && cfg.AIKey != "" && w != nil {
			c.Image, err = w.Image(ctx, draft)
			if err != nil {
				return err
			}
			c.Alt = draft.Alt
		} else {
			c.Image = art.Render(draft.Title, draft.Punchline)
			c.Alt = art.Alt(draft.Title, draft.Punchline)
		}
	}
	if c.Kind == "post" && c.Network == "" {
		if d.Mention != "keep" && d.Mention != "suggest" {
			c.Body = strippedMention(c)
			c.MentionName, c.MentionURL, c.MentionQuestion, c.TagResearchKey = "", "", "", ""
		}
		if c.MentionName != "" && !exactMention(c.Body, c.MentionName) {
			c.Body += keepInvitation(old)
		}
	}
	if c.GiphyID != "" && (c.Publish != nil && c.needsStill() || c.GiphyQuery != "" && c.Body != old.Body) {
		c.awaitGiphy()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	current := a.st.Settings
	if ctx.Err() != nil || p.telegram != nil && !a.okTelegram("revise", p) || p.phone != nil && (p.phone != a.Phone || !p.phone.valid()) || a.st.Live != live || a.st.Paused || a.backup.restoring || day(a.now()) != old.Day ||
		current.Account != cfg.Account || current.XAccount != cfg.XAccount || current.Email != cfg.Email ||
		current.Threads.Profile != cfg.Threads.Profile || current.Threads.Token != cfg.Threads.Token ||
		writerIdentity(current) != writerIdentity(cfg) || current.AIKey != cfg.AIKey || current.CloudImages != cfg.CloudImages {
		return ErrStale
	}
	return a.mutate(func(s *State, b *Board) error {
		prior := b.card(old.ID)
		now := a.now()
		if prior == nil || prior.Status != "review" || prior.Rev != p.Rev || prior.hash() != signature || changedDestination && !b.originalEligible(old, now) {
			return ErrStale
		}
		if c.Kind == "post" && changedDestination {
			posts := 0
			for _, other := range b.Cards {
				if other.ID != old.ID && other.Day == day(now) && other.Kind == "post" && other.Network == c.Network {
					posts++
					if c.Body == other.Body || c.URL != "" && c.URL == other.URL {
						return errors.New("This story already has a post on that account.")
					}
				}
			}
			if posts >= 4 {
				return errors.New("Today’s four posts for this destination are already reserved.")
			}
			c.Reason = "Adapted from your previous draft."
		}
		if !reply && d.Mention == "suggest" && !invitation.apply(b, &c, now) {
			return errors.New("No eligible connection matched this topic. The previous draft is unchanged.")
		}
		if c.Kind == "post" {
			if err := checkMention(b, c, now); err != nil {
				return err
			}
		}
		if live && rewrite && (c.Kind == "comment" || c.Kind == "reply") && b.replyTier1(c) != brief.Tier1 {
			return ErrStale
		}
		if c.Kind == "comment" && c.Network == "x" && !b.xTargetMatches(c) {
			return ErrStale
		}
		if c.Kind == "discussion" {
			x := b.discussionFor(c, now)
			if x == nil {
				return ErrStale
			}
			x.Reply = c.Body
			x.Edited = true
			x.Rev++
		} else if err := b.guardPackage(c, now); err != nil {
			return err
		}
		if err := c.validate(); err != nil {
			return err
		}
		if c.hash() == signature && slices.Equal(c.Thread, old.Thread) {
			return errors.New("The draft did not change. Try a more specific direction.")
		}
		c.Feedback = p.Feedback
		c.PreviousBody = strings.Join(append([]string{old.Body}, old.Thread...), "\n\n")
		c.PreviousComment = old.Comment
		c.Status = "review"
		c.Rev++
		c.ApprovedHash, c.Result, c.Permalink = "", "", ""
		c.Approved, c.Expires = 0, 0
		*prior = c
		b.log(now, "Revision ready", c.Title, "")
		return nil
	})
}
