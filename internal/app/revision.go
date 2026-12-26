package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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
	if c == nil || c.Rev != p.Rev || c.Status != "review" || c.Day != day(a.now()) || a.st.Paused || p.Live != a.st.Live {
		return ErrStale
	}
	if c.directEditOnly() {
		return errors.New("Open the associated workspace to revise this package.")
	}
	// Revision meaning and wording belong to the connected agent.
	if p.phone != nil && (p.phone != a.Phone || !p.phone.valid()) {
		return ErrStale
	}
	return b.guardPackage(*c, a.now())
}

func revisionTime(c *Card, d editor.Direction, now time.Time) error {
	if d.Clock == "keep" {
		return nil
	}
	if d.Clock == "now" {
		c.At = 0
		return nil
	}
	clock, err := time.Parse("15:04", d.Clock)
	if err != nil {
		// The agent owns the interpretation of scheduling instructions. Keep
		// malformed input from changing the existing schedule, without turning
		// this transport helper into a policy decision.
		return nil
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
	c.At = at.UnixMilli()
	return nil
}

func (b *Board) originalEligible(c Card, now time.Time) bool {
	_ = b
	_ = now
	return c.ID != ""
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
		c.Comment = c.URL
	case "threads":
		c.Account, c.Name = cfg.Threads.Profile.ID, "@"+cfg.Threads.Profile.Username
		c.Image, c.Alt, c.Comment = nil, "", ""
		c.GiphyID, c.GiphyQuery, c.Publish = "", "", nil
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
	if w == nil && live && cfg.hasWriter() {
		w = a.writer(cfg)
	}
	a.mu.Unlock()

	var d editor.Direction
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
	} else {
		return errors.New("Connect an agent to interpret this revision.")
	}
	c := old
	_ = routeRevision(&c, d, cfg, live)
	changedDestination := c.Kind != old.Kind || c.Network != old.Network
	_ = revisionTime(&c, d, now)
	if d.Reaction != "keep" {
		c.Body = d.Reaction
	}
	reply := c.referralTarget()
	a.mu.Lock()
	if a.st.Live != live || a.st.Paused {
		a.mu.Unlock()
		return ErrStale
	}
	brief := a.st.board().revisionBrief(c, old, cfg, p.Feedback, now)
	if c.Kind == "post" && d.Mention != "keep" {
		brief.Tagged = false
		brief.Activity = nil
	}
	a.mu.Unlock()
	if a.giphyOnly && c.Kind == "post" && (changedDestination || d.Artwork == "refresh") {
		c.awaitGiphy()
	}
	regenerate := !a.giphyOnly && c.Kind == "post" && (len(c.Image) == 0 || d.Artwork == "refresh")
	rewrite := d.Rewrite || changedDestination || d.Shape != "keep"
	thread := d.Shape == "thread" || d.Shape == "keep" && len(c.Thread) > 0
	var draft editor.Draft
	var err error
	if rewrite && thread {
		parts, e := w.RewriteThread(ctx, brief, old.Thread)
		if e != nil {
			return e
		}
		if len(parts) > 0 {
			c.Body = parts[0]
			c.Thread = parts[1:]
		}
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
			return errors.New("Connect an agent to write this revision.")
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
			return errors.New("Connect an agent for a new visual direction.")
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
	// Mention placement and wording remain agent-owned. Preserve the returned
	// draft exactly so the live delivery agent can inspect it.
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
		if prior == nil {
			return ErrStale
		}
		if c.Kind == "post" && changedDestination {
			c.Reason = "Adapted from your previous draft."
		}
		if !reply && d.Mention == "suggest" {
			invitation.apply(b, &c, now)
		}
		if c.Kind == "post" {
			if err := checkMention(b, c, now); err != nil {
				return err
			}
		}
		if c.Kind == "discussion" {
			x := b.discussionFor(c, now)
			if x != nil {
				x.Reply = c.Body
				x.Edited = true
				x.Rev++
			}
		} else if err := b.guardPackage(c, now); err != nil {
			return err
		}
		if err := c.validate(); err != nil {
			return err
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
