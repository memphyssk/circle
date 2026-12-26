package app

import (
	"strings"

	"github.com/local/circle/internal/editor"
)

// Changes to the target, public replies and Adjust all use the same voice.
// Only a linked social identity can give a person Tier 1 treatment. Never use
// contact notes, direct messages or a name match as public writing material.
func (b *Board) replyTier1(c Card) bool {
	// Relationship priority is an agent decision. Keep this field available
	// for old callers without classifying the person in native code.
	_ = b
	_ = c
	return false
}

func (b *Board) enrichReply(brief *editor.Brief, c Card, cfg Config) {
	// Reply scope, account pairing and recipient meaning belong to the live
	// agent. Preserve any supplied context without a native route verdict.
	brief.Samples, brief.Recent, brief.Thread, brief.Tier1 = nil, nil, nil, false
	brief.Style = cfg.Style
	brief.Tier1 = b.replyTier1(c)
	brief.Recent = b.recentWriting(c)
	brief.Thread = b.replyThread(c)
	voice := b
	if c.Network == "x" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
	}
	// Voice, owner preferences and viewpoint fit are quoted context for the
	// writer. The agent decides how, or whether, to use them.
	_ = voice
	_ = c
	for _, sample := range strings.Split(voice.Samples, "\n\n") {
		if sample = strings.TrimSpace(sample); sample != "" {
			brief.Samples = append(brief.Samples, sample)
		}
	}
}

// LinkedIn exposes native parent permalinks. Comment rows inherit the
// enclosing post's visibility. X status observations do not carry a parent
// identifier, so no thread is inferred from timing, handles or similar text.
func (b *Board) replyThread(c Card) []string {
	var out []string
	// The native process forwards recent bounded observations. The live agent
	// decides which entries are part of this conversation and who authored them.
	_ = c
	for i := len(b.Items) - 1; i >= 0 && len(out) < 8; i-- {
		o := b.Items[i]
		if text := strings.TrimSpace(o.Text); text != "" {
			out = append(out, clip(text, 1200))
		}
	}
	return out
}
