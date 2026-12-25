package app

import (
	"errors"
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
	if err := b.checkReferral(c, now); err != nil {
		return err
	}
	if c.Campaign != nil {
		if err := b.allowedCampaign(c, now); err != nil {
			return err
		}
	}
	if c.Scout != nil {
		if err := b.allowedScout(c, now); err != nil {
			return err
		}
	}
	if c.Manual {
		return errors.New("Prepare and review the complete Chrome package in Formats first.")
	}
	if c.Publish != nil {
		if err := c.checkPublication(); err != nil {
			return err
		}
	}
	if c.FormatID != "" {
		if err := b.allowFormat(c, now); err != nil {
			return err
		}
	}
	if c.Amplify != nil {
		if err := b.allowedAmplify(c, now); err != nil {
			return err
		}
	}
	if c.Memory != nil {
		if err := b.allowedMemory(c, now); err != nil {
			return err
		}
	}
	if c.Trip != nil {
		if err := b.allowedTrip(c, now); err != nil {
			return err
		}
	}
	return b.allowedIdea(c, now)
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
