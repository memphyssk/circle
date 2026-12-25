package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/editor"
)

// Only the local engine selects a publishing account or resolves a source URL.
// Each fingerprint covers the original text, channel, URL and observed author.
type campaignBinding struct {
	Objective string
	Sources   [2]string
}
type campaignPlan struct {
	ResearchKey          string `json:",omitempty"`
	ID, Account, Network string
	Created              int64
	Binding              campaignBinding
	Draft                editor.Campaign
}
type campaignPreview struct {
	Network, Objective, Body, Caption, FollowUp, Measure string
	Sources                                              [2]ideaSource
}
type campaignInput struct {
	researchKeys     map[[2]int]string
	network, account string
	brief            editor.CampaignBrief
	sources          []ideaSource
}

func campaignChannel(s ideaSource) string {
	channel, _, _ := strings.Cut(s.Channel, " · ")
	return strings.TrimSpace(channel)
}

func campaignFresh(s ideaSource, now time.Time) bool {
	if campaignChannel(s) == "Reddit" && s.at < now.Add(-48*time.Hour).UnixMilli() {
		return false
	}
	return s.at >= now.AddDate(0, 0, -7).UnixMilli() && editor.XSource(s.URL)
}

// The daily queue rolls over at midnight. Preserve just the original
// experiment headline and two evidence digests alongside its impact record.
type campaignRecord struct {
	Title   string
	Sources [2]string
}

func (b *Board) campaignResults(used map[string]bool, now time.Time) []string {
	var ids []string
	for id, c := range b.Hub.CampaignHistory {
		if d, ok := b.Impact.Cards[id]; ok && d.Day >= day(now.AddDate(0, 0, -28)) {
			ids = append(ids, id)
			for _, key := range c.Sources {
				used[key] = true
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		x, y := b.Impact.Cards[ids[i]], b.Impact.Cards[ids[j]]
		if x.Created == y.Created {
			return ids[i] < ids[j]
		}
		return x.Created > y.Created
	})
	var result []string
	for _, id := range ids[:min(len(ids), 8)] {
		d := b.Impact.Cards[id]
		info := strategyNetwork(d.Network) + " · " + d.Area + " · " + d.Status
		if d.Day < day(now) && d.Status == "review" {
			info = strategyNetwork(d.Network) + " · expired unreviewed"
		}
		if d.Status == "confirmed" && d.Post != "" {
			if d.Network == "x" {
				if x, ok := b.Impact.X[d.Post]; ok && x.Replies != nil {
					info += fmt.Sprintf(" · %d replies", *x.Replies)
				}
			} else if post, ok := b.Impact.Posts[d.Post]; ok {
				info += fmt.Sprintf(" · %d reactions", post.Reactions)
			}
		}
		result = append(result, info+" · "+b.Hub.CampaignHistory[id].Title)
	}
	return result
}

func (b *Board) campaignInput(cfg Config, now time.Time) (in campaignInput) {
	goal := b.Mission.lead()
	if goal == "" || cfg.Account == "" && cfg.XAccount == "" {
		return
	}
	in.account = cfg.Account
	in.brief.Network = "LinkedIn"
	in.brief.Objective = goal
	voice := b
	if cfg.Account == "" || (cfg.XAccount != "" && cfg.XWrite && !cfg.Write) {
		in.network, in.account, in.brief.Network = "x", cfg.XAccount, "X"
		voice = &Board{Voice: b.XVoice, Samples: b.XSamples}
	}
	in.brief.Voice = b.authorStyle(voice, in.network, cfg.Style)
	used := map[string]bool{}
	in.brief.Recent = b.campaignResults(used, now)
	for _, p := range b.Hub.Campaigns {
		if p.Created > now.Add(-72*time.Hour).UnixMilli() {
			for _, key := range p.Binding.Sources {
				used[key] = true
			}
		}
	}
	known := map[string]string{}
	for _, p := range b.People {
		label := "A connection"
		if p.Star {
			label = "A starred connection"
		}
		for _, profile := range []string{p.Profile, p.XProfile} {
			if profile != "" {
				known[relIdentity(profile)] = label
			}
		}
	}
	// Give each channel a turn before taking second and subsequent examples.
	// Keep the strongest six per channel, with a small preference for mission fit.
	type candidate struct {
		source ideaSource
		signal editor.CampaignSignal
		fit    int
	}
	var pool []candidate
	counts := map[string]int{}
	excluded := b.scoutExcluded()
	for _, s := range b.ideaSources(now) {
		channel := campaignChannel(s)
		if channel == "" || counts[channel] >= 32 || !campaignFresh(s, now) || used[s.fingerprint()] || sameProfile(cfg.Account, s.author) || sameProfile(cfg.XAccount, s.author) {
			continue
		}
		text, label := s.Title+" "+s.Text, "Public reporting"
		fit := 0
		if s.author != "" {
			text, label = authorWords(s.Text), known[relIdentity(s.author)]
			if label == "" {
				label = "Public contributor outside saved contacts"
				if goal == "expansion" {
					fit++
				}
			} else if goal == "relationships" {
				fit++
			}
			if scoutCommercial.MatchString(text) {
				label += " with a possible business opening"
				if goal == "business" {
					fit++
				}
			}
			if scoutConnector.MatchString(text) {
				label += " discussing an event"
			}
		}
		if len(strings.Fields(text)) < 4 || scoutContains(excluded, text) {
			continue
		}
		counts[channel]++
		pool = append(pool, candidate{s, editor.CampaignSignal{Channel: channel, Text: text, Context: label}, fit})
	}
	if len(counts) < 2 {
		return
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].fit > pool[j].fit })
	for round := 0; round < 6; round++ {
		clear(counts)
		for _, item := range pool {
			counts[item.signal.Channel]++
			if counts[item.signal.Channel] != round+1 {
				continue
			}
			in.sources = append(in.sources, item.source)
			in.brief.Signals = append(in.brief.Signals, item.signal)
			if len(in.sources) == 24 {
				return
			}
		}
	}
	return
}

func (b *Board) campaignEvidence(now time.Time) map[string]ideaSource {
	return campaignIndex(b.ideaSources(now), now)
}

func campaignIndex(sources []ideaSource, now time.Time) map[string]ideaSource {
	index := map[string]ideaSource{}
	for _, s := range sources {
		if campaignFresh(s, now) {
			index[s.fingerprint()] = s
		}
	}
	return index
}

func (x campaignBinding) resolve(index map[string]ideaSource) ([2]ideaSource, bool) {
	s := [2]ideaSource{index[x.Sources[0]], index[x.Sources[1]]}
	ok := s[0].URL != "" && s[1].URL != "" && s[0].URL != s[1].URL && !strings.EqualFold(campaignChannel(s[0]), campaignChannel(s[1]))
	return s, ok
}

func (p campaignPlan) preview(b *Board, cfg Config, now time.Time, index map[string]ideaSource) *campaignPreview {
	if p.Created <= now.Add(-72*time.Hour).UnixMilli() || p.Account == "" || p.Account != scoutOwner(cfg, true, p.Network) || !b.Mission.active(p.Binding.Objective) {
		return nil
	}
	sources, ok := p.Binding.resolve(index)
	if !ok {
		return nil
	}
	v := p.Draft
	return &campaignPreview{strategyNetwork(p.Network), p.Binding.Objective, v.Body, v.Caption, v.FollowUp, v.Measure, sources}
}

func (b *Board) mergeCampaigns(in campaignInput, drafts []editor.Campaign, cfg Config, now time.Time) {
	if len(drafts) == 0 || b.Mission.lead() != in.brief.Objective || scoutOwner(cfg, true, in.network) != in.account {
		return
	}
	index := b.campaignEvidence(now)
	used := map[string]bool{}
	keep := []campaignPlan{}
	for _, p := range b.Hub.Campaigns {
		if p.preview(b, cfg, now, index) == nil {
			continue
		}
		keep = append(keep, p)
		for _, key := range p.Binding.Sources {
			used[key] = true
		}
	}
	for _, d := range drafts {
		if d.Primary < 0 || d.Secondary < 0 || d.Primary >= len(in.sources) || d.Secondary >= len(in.sources) {
			continue
		}
		keys := [2]string{in.sources[d.Primary].fingerprint(), in.sources[d.Secondary].fingerprint()}
		p := campaignPlan{ResearchKey: in.researchKeys[[2]int{d.Primary, d.Secondary}], ID: id(), Account: in.account, Network: in.network, Created: now.UnixMilli(), Binding: campaignBinding{in.brief.Objective, keys}, Draft: d}
		if used[keys[0]] || used[keys[1]] || p.preview(b, cfg, now, index) == nil {
			continue
		}
		used[keys[0]], used[keys[1]] = true, true
		keep = append(keep, p)
	}
	b.Hub.Campaigns = keep[max(0, len(keep)-6):]
}

func (b *Board) queueCampaign(s *State, key string, now time.Time) error {
	if !s.Live || s.Paused {
		return ErrStale
	}
	for i, p := range b.Hub.Campaigns {
		if p.ID != key {
			continue
		}
		v := p.preview(b, s.Settings, now, b.campaignEvidence(now))
		if v == nil {
			return ErrStale
		}
		d := p.Draft
		c := Card{Campaign: &p.Binding, Kind: "post", Account: p.Account, Network: p.Network, Name: "Your LinkedIn profile",
			Title: d.Title, Target: d.Title, Source: "Campaign · " + p.Binding.Objective, Reason: d.Why + " " + d.FollowUp + " " + d.Measure,
			Body: d.Body, URL: v.Sources[0].URL, Comment: v.Sources[0].URL}
		if b.giphyOnly {
			c.awaitGiphy()
		} else {
			c.Image = art.Render(d.Title, d.Caption)
			c.Alt = art.Alt(d.Title, d.Caption)
		}
		b.attachWritingResearch(&c, p.ResearchKey)
		if p.Network == "x" {
			c.Name = "Your X account"
		} else {
			c.Comment += "\n" + v.Sources[1].URL
		}
		for _, other := range b.Cards {
			if other.Day == day(now) && other.Body == c.Body {
				return errors.New("This post is already on today’s list.")
			}
		}
		if err := c.validate(); err != nil {
			return err
		}
		if err := b.add(c, now); err != nil {
			return err
		}
		b.Hub.Campaigns = append(b.Hub.Campaigns[:i], b.Hub.Campaigns[i+1:]...)
		b.log(now, "Campaign draft ready", d.Title, "")
		return nil
	}
	return ErrStale
}

func (b *Board) allowedCampaign(c Card, now time.Time) error {
	sources, ok := c.Campaign.resolve(b.campaignEvidence(now))
	if !ok || c.Kind != "post" || c.URL != sources[0].URL {
		return errors.New("Campaign evidence changed or expired. Refresh Opportunities for a new draft.")
	}
	return nil
}

// Research only the two public signals chosen for each campaign. The second
// pass sees just that pair, so it cannot attach findings to a different story.
func (in *campaignInput) researchCampaigns(ctx context.Context, cfg Config, drafts []editor.Campaign, lookup writingLookup, write func(context.Context, editor.CampaignBrief) ([]editor.Campaign, error)) ([]editor.Campaign, error) {
	var ready []editor.Campaign
	var issue error
	in.researchKeys = map[[2]int]string{}
	for _, d := range drafts {
		brief := in.brief
		pair := [2]int{d.Primary, d.Secondary}
		brief.Signals = []editor.CampaignSignal{brief.Signals[pair[0]], brief.Signals[pair[1]]}
		seed := publicWritingSeed("post", brief.Signals[0].Text, brief.Signals[1].Text)
		// Start with the selected reporting. Social profiles and post URLs
		// stay in the local binding, never in a web request.
		for _, idx := range pair {
			src := in.sources[idx]
			if src.author == "" {
				if link := walkLink(editor.ResearchSource{Title: src.Title, URL: src.URL}); link.URL != "" {
					seed.Links = append(seed.Links, link)
				}
			}
		}
		report, err := lookup(ctx, cfg, seed)
		if err != nil {
			issue = err
			continue
		}
		if report.Key == "" {
			ready = append(ready, d)
			continue // Research disabled.
		}
		brief.Evidence = report.writingEvidence()
		revisions, err := write(ctx, brief)
		if err != nil {
			issue = err
			continue
		}
		for _, v := range revisions {
			v.Primary, v.Secondary = pair[v.Primary], pair[v.Secondary]
			in.researchKeys[[2]int{v.Primary, v.Secondary}] = report.Key
			ready = append(ready, v)
		}
	}
	return ready, issue
}
