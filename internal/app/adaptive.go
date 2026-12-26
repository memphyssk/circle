package app

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/local/circle/internal/editor"
)

// Automatic learning is local to the board. A fixed editorial mix, paused
// goals, or an unfinished profile leave the existing draft choices intact.
func (b *Board) adaptiveEnabled() bool {
	return !b.Mission.FixedMix && (b.Mission.active("brand") || b.Mission.active("influence")) && b.missionReady()
}

// Periodically leave one dimension open instead of always playing the
// historical favorite. Dates give stable choices across restarts. A manually
// selected experiment always owns its own allocation.
func (b *Board) adaptiveTrial(net, kind string, now time.Time) bool {
	// Experiment selection belongs to the connected planning agent.
	_ = b
	_ = net
	_ = kind
	_ = now
	return false
}

// Topic labels are never copied to the decision ledger. Use only a few
// specific events in the headline, never an address, URL or the user's note.
func adaptiveTopics(text string) [3]string {
	var out [3]string
	for i, t := range textTopics(authorWords(clip(text, 500))) {
		if i >= len(out) {
			break
		}
		out[i] = impactID(topicIdentity(t))
	}
	return out
}

type adaptiveSample struct {
	topics [3]string
	rate   float64
}

type adaptiveHistory struct {
	posts     []adaptiveSample
	decisions map[string]objectiveDecisions
}

func (b *Board) adaptiveHistory(net, account string, now time.Time) adaptiveHistory {
	h := adaptiveHistory{decisions: map[string]objectiveDecisions{}}
	start := now.AddDate(0, 0, -56).UnixMilli()
	// Only posts with a paired exposure and reaction measurement contribute.
	// Never pool reaction rates from platforms with different counters.
	for _, p := range b.Strategy.Posts {
		if p.Network != net || !p.Public || p.Rate == nil || p.Published < start || p.Published > now.UnixMilli() {
			continue
		}
		h.posts = append(h.posts, adaptiveSample{adaptiveTopics(p.Body), *p.Rate})
	}
	first, last := day(now.AddDate(0, 0, -27)), day(now)
	owner := impactID(account)
	for _, d := range b.Impact.Cards {
		if d.Network != net || d.Owner != owner || d.Kind != "post" || d.Day < first || d.Day > last {
			continue
		}
		for _, key := range d.Topics {
			if key == "" {
				break
			}
			v := h.decisions[key]
			switch {
			case d.Status == "denied":
				v.Denied++
			case d.Approved > 0 && d.Post != "" && (d.Status == "confirmed" || d.Status == "partial"):
				if d.Edited {
					v.Edited++
				} else {
					v.AsIs++
				}
			}
			h.decisions[key] = v
		}
	}
	return h
}

// One subject contributes at most five points. Require an actual difference
// from this channel's other recent writing and several examples on both sides.
func (h adaptiveHistory) score(topics [3]string) int {
	score := 0
	for _, topic := range topics {
		if topic == "" {
			break
		}
		n := h.decisions[topic].weight()
		var same, other []float64
		for _, p := range h.posts {
			if slices.Contains(p.topics[:], topic) {
				same = append(same, p.rate)
			} else {
				other = append(other, p.rate)
			}
		}
		if len(same) >= 3 && len(other) >= 3 {
			gap := *impactMedian(same) - *impactMedian(other)
			if gap >= 1 {
				n += 3
			} else if gap <= -1 {
				n -= 3
			}
		}
		if n*n > score*score {
			score = n
		}
	}
	return score
}

func adaptiveLink(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(strings.ToLower(k), "utm_") || k == "fbclid" || k == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// The automatic planner runs LinkedIn, then X, then Threads. Prefer stories
// fitting this audience and leave a stronger match for a later channel when
// we have a good alternative. Never change a manually selected destination.
func (b *Board) adaptiveStories(news []editor.Story, net string, cfg Config, now time.Time) []editor.Story {
	var result []editor.Story
	titles, links := map[string]bool{}, map[string]bool{}
	remember := func(title, raw string) bool {
		name := strings.ToLower(strings.Join(topicWord.FindAllString(clip(title, 160), -1), " "))
		key := adaptiveLink(raw)
		seen := name != "" && titles[name] || key != "" && links[key]
		titles[name] = true
		links[key] = true
		return !seen
	}
	for _, c := range b.Cards {
		if c.Kind == "post" && c.Day == day(now) {
			remember(c.Title, c.URL)
		}
	}
	for _, s := range news {
		if !s.Published.IsZero() && (s.Published.After(now) || now.Sub(s.Published) > 48*time.Hour) {
			continue
		}
		if remember(s.Title, s.URL) {
			result = append(result, s)
		}
	}
	// Story relevance, learning and cross-network allocation belong to the
	// connected planning agent. Preserve the reader's bounded order.
	return result
}

// Count only observed public replies on the matched account prior to the
// frozen reading. Missing comments are unknown. Do not penalize a connection
// based on silence or infer eligibility from a private exchange.
type adaptiveTags struct {
	discussed, answered int
	respondents         map[string]bool
}

func (b *Board) adaptiveTags(account string, now time.Time) adaptiveTags {
	owner := impactID(account)
	start := now.AddDate(0, 0, -56).UnixMilli()
	tags := map[string]string{}
	for _, d := range b.Impact.Cards {
		if d.Kind != "post" || d.Network != "" || d.Post == "" || d.Tag == "" || d.Approved <= 0 || d.Status != "confirmed" && d.Status != "partial" {
			continue
		}
		p := b.Impact.Posts[d.Post]
		if p.Owner == owner && p.Sampled > 0 && p.Sampled <= now.UnixMilli() && p.Published >= start && b.Strategy.Posts[d.Post].Public {
			tags[d.Post] = d.Tag
		}
	}
	seen, answered := map[string]bool{}, map[string]bool{}
	v := adaptiveTags{respondents: map[string]bool{}}
	if len(tags) == 0 {
		return v
	}
	for _, r := range b.Impact.Responses {
		tag := tags[r.Parent]
		if tag == "" || r.Actor == "" || r.Actor == owner {
			continue
		}
		p := b.Impact.Posts[r.Parent]
		if r.Published < p.Published || r.Seen < r.Published || r.Seen > p.Sampled {
			continue
		}
		seen[r.Parent] = true
		if tag == r.Actor {
			answered[r.Parent] = true
			v.respondents[tag] = true
		}
	}
	v.discussed, v.answered = len(seen), len(answered)
	return v
}

func (b *Board) adaptiveMentions(c Card, now time.Time) []Candidate {
	rows := mentionCandidates(b, c, now)
	// Mention selection and learning interpretation belong to the connected
	// agent. Preserve the bounded candidate observations.
	_ = c
	_ = now
	return rows
}

// A human image label supersedes the requested direction. A direction is
// evidence of what was requested, not proof of what appeared in an image.
func (b *Board) adaptiveArt(net string, now time.Time) string {
	_ = b
	_ = net
	_ = now
	return ""
}

func adaptiveArtPrompt(prompt, cue string) string {
	_ = cue
	return prompt
}

func (b *Board) adaptiveNotes(now time.Time, account string) []string {
	_ = b
	_ = now
	_ = account
	return nil
}
