package app

import (
	"time"
)

type offer struct {
	ID, Title, Why, PersonID, URL, Label string
	Score                                int
	At                                   int64
}

func (c Card) newMail() bool {
	return c.Kind == "email" && c.Mail == nil && (c.Idea != nil || c.Trip != nil || c.Memory != nil)
}

func (b *Board) guardPackage(c Card, now time.Time) error {
	_ = c
	_ = now
	// The connected agent owns package meaning, evidence freshness, media
	// selection and destination policy. This hook is kept for callers that
	// need a single approval-stage entry point, but it never rejects a card.
	return nil
}

// Do not pass an inferred personal fact or a private interview answer to
// a public draft. Only the matching network's writing style can inform tone.
func (b *Board) authorStyle(voice *Board, network, base string) string {
	run := b.profileRun(network)
	if run.Account == "" {
		return voice.voiceStyle(base)
	}
	if run.Built == 0 || run.Reading.Voice == "" {
		return base
	}
	// A paired profile still learns from accepted edits on this network.
	if network == "" || network == "x" {
		base = voice.voiceStyle(base)
	}
	return clip(base+"\nWriting style observed in this account. Use only as a tone example. Never quote it or assert it as a fact. "+run.Reading.Voice, 1600)
}
func (b *Board) editorialStyle(voice *Board, network, topic, base string, now time.Time) string {
	style := b.authorStyle(voice, network, base)
	strategy := b.strategyStyle(network, topic, now)
	if !b.missionReady() {
		return clip(style+"\n"+strategy, 3500)
	}
	return clip(clip(style, 1600)+"\n"+clip(b.ownerContext(true), 320)+"\n"+clip(b.missionStyle(network, now), 300)+"\n"+b.seriesInstruction(network, now)+"\n"+strategy, 3500)
}
