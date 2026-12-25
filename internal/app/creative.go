package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Give the writer examples of recent proposals and public work on this account.
// A repeated point and an intentional follow-up can have very similar wording.
// Keep direct correspondence and contacts out of the comparison.
func (b *Board) recentWriting(c Card) []string {
	if c.Account == "" || (c.Network != "" && c.Network != "x") || (c.Kind != "post" && c.Kind != "comment" && c.Kind != "reply") {
		return nil
	}
	var recent []string
	seen := map[string]bool{}
	add := func(v string) {
		v = clip(strings.TrimSpace(v), 600)
		if v != "" && !seen[v] {
			recent = append(recent, v)
			seen[v] = true
		}
	}
	for i := len(b.Cards) - 1; i >= 0 && len(recent) < 6; i-- {
		other := b.Cards[i]
		if c.ID != "" && other.ID == c.ID || other.Account != c.Account || other.Network != c.Network || other.Kind != c.Kind || other.Amplify != nil || c.Kind != "post" && other.URL != c.URL {
			continue
		}
		add(strippedMention(other))
	}
	if c.Kind == "post" {
		for _, post := range b.Strategy.byDate() {
			if post.Public && post.Network == c.Network && (c.Network != "x" || xOwnedStatus(post.URL, c.Account)) {
				add(post.Body)
			}
			if len(recent) >= 10 {
				break
			}
		}
	}
	return recent
}

type invitationWriter interface {
	Invite(context.Context, editor.Brief, []editor.PublicVoice) (editor.Invitation, error)
}
type invitationDraft struct {
	candidate Candidate
	report    researchItem
	question  string
}

// Ask about an optional tag only after the actual post is available. The model
// can decline or select an index, never supply a destination or profile name.
func (a *Engine) invite(ctx context.Context, c Card, brief editor.Brief, cfg Config, w invitationWriter) (invitationDraft, error) {
	if w == nil || !cfg.hasWriter() {
		return invitationDraft{}, errors.New("Connect the writer to suggest a tag.")
	}
	if c.Network != "" || c.Kind != "post" || c.Account == "" || strings.Contains(c.Body, "@") || len([]rune(c.Body)) >= 2650 {
		return invitationDraft{}, nil
	}
	a.mu.Lock()
	if !a.st.Live || a.st.Paused || writerIdentity(cfg) != writerIdentity(a.st.Settings) || c.Account != a.st.Settings.Account {
		a.mu.Unlock()
		return invitationDraft{}, ErrStale
	}
	b := &a.st.Real
	candidates := b.adaptiveMentions(c, a.now())
	people := make([]editor.PublicVoice, 0, min(12, len(candidates)))
	for _, p := range candidates[:cap(people)] {
		v := editor.PublicVoice{Name: p.Name, Evidence: p.Reason}
		if !b.Research.Off {
			history, _ := b.activityHistory(cfg, b.activityProfiles(cfg, p.Profile), "", a.now())
			v.Activity = activityHints(history, 6)
		}
		people = append(people, v)
	}
	a.mu.Unlock()
	if len(people) == 0 {
		return invitationDraft{}, nil
	}
	brief.Previous = c.Body
	choice, err := w.Invite(ctx, brief, people)
	if err != nil {
		return invitationDraft{}, err
	}
	if choice.Choice < 1 || choice.Choice > len(people) || choice.Question == "" {
		return invitationDraft{}, nil
	}
	return invitationDraft{candidate: candidates[choice.Choice-1], question: choice.Question}, nil
}

// Recheck the original evidence under the board lock before including the
// suggestion on an unapproved card. A change must never substitute another name.
func (v invitationDraft) apply(b *Board, c *Card, now time.Time) bool {
	if v.question == "" || !slices.Contains(b.adaptiveMentions(*c, now), v.candidate) {
		return false
	}
	proposed := *c
	proposed.MentionQuestion = v.question
	proposed.Body += "\n\n@" + v.candidate.Name + ", " + v.question
	if setMention(b, &proposed, v.candidate.Profile, now) != nil || proposed.validate() != nil {
		return false
	}
	if v.report.Key != "" {
		if b.Research.Off || v.report.Profile != proposed.MentionURL {
			return false
		}
		proposed.TagResearchKey = v.report.Key
		b.rememberActivity(v.report)
	}
	*c = proposed
	return true
}

// Only the final sentence generated for this connection is detachable. Older
// cards used a single stock question and have no MentionQuestion field.
func generatedInvitation(c Card) string {
	if c.MentionName == "" {
		return ""
	}
	question := c.MentionQuestion
	if question == "" {
		question = "what would you add?"
	}
	suffix := "\n\n@" + c.MentionName + ", " + question
	if strings.HasSuffix(c.Body, suffix) {
		return suffix
	}
	return ""
}

func keepInvitation(c Card) string {
	if suffix := generatedInvitation(c); suffix != "" {
		return suffix
	}
	if c.MentionName != "" {
		return "\n\n@" + c.MentionName
	}
	return ""
}

// First select a plausible contributor. Only then browse that person's
// conversations, before committing to the angle, closing question and art.
// No extra access to the remaining candidate profiles is needed.
func (a *Engine) tailorInvitation(ctx context.Context, c Card, brief editor.Brief, cfg Config, w invitationWriter, reviseBody bool) (invitationDraft, *editor.Draft, error) {
	initial, err := a.invite(ctx, c, brief, cfg, w)
	if err != nil || initial.question == "" {
		return initial, nil, err
	}
	p := initial.candidate
	rows, err := a.memberActivity(ctx, cfg, p.Profile, "", false)
	if err != nil {
		return invitationDraft{}, nil, err
	}
	if len(rows) == 0 || len(rows) == 1 && rows[0].Kind == "post" && rows[0].Checked == 0 {
		return initial, nil, nil
	}
	a.mu.Lock()
	ok := a.st.Live && !a.st.Paused && !a.st.Real.Research.Off && slices.Contains(a.st.Real.adaptiveMentions(c, a.now()), p)
	a.mu.Unlock()
	if !ok {
		return invitationDraft{}, nil, ErrStale
	}
	var revised *editor.Draft
	brief.Tagged = true
	brief.Activity = activityHints(rows, 16)
	brief.Previous = c.Body
	if writer, ok := w.(conversationWriter); ok && reviseBody {
		d, err := writer.Write(ctx, brief)
		if err != nil {
			return invitationDraft{}, nil, err
		}
		if d.Body == "" || strings.Contains(d.Body, "@") || d.Comment != c.Comment {
			return invitationDraft{}, nil, nil
		}
		revised = &d
		brief.Previous = d.Body
	}
	choice, err := w.Invite(ctx, brief, []editor.PublicVoice{{Name: p.Name, Evidence: p.Reason, Activity: activityHints(rows, 6)}})
	if err != nil || choice.Choice != 1 || choice.Question == "" {
		return invitationDraft{}, nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	b := &a.st.Real
	if !a.researchCurrent(cfg, b.Research.Paid, true) || len(b.linkedActivity(rows, cfg, p.Profile)) != len(rows) {
		return invitationDraft{}, nil, ErrStale
	}
	if revised != nil {
		c.Body = revised.Body
	}
	if !slices.Contains(b.adaptiveMentions(c, a.now()), p) {
		return invitationDraft{}, nil, nil
	}
	now := a.now().UnixMilli()
	report := researchItem{Key: relKey("tag", activityScope(cfg), p.Profile, c.Body), Area: "draft", Kind: "activity", Status: "ready", Title: p.Name, Profile: p.Profile, At: now, Attempt: now, Provider: "Public activity"}
	report.attachActivity(rows, cfg)
	return invitationDraft{candidate: p, question: choice.Question, report: report}, revised, nil
}
