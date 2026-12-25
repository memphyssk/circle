package editor

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrThreadsText = errors.New("Use English text up to 500 characters on Threads, without links or @mentions.")

// Threads counts emoji by UTF-8 bytes. Keep the conservative estimate for
// pictographs and emoji sequences in sync with web/threads.js.
func ThreadsWeight(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r >= 0x1f000 && r <= 0x1faff, r >= 0x2300 && r <= 0x27ff, r >= 0x2b00 && r <= 0x2bff, r == 0x200d, r == 0xfe0f, r == 0x20e3:
			n += utf8.RuneLen(r)
		default:
			n++
		}
	}
	return n
}

func ThreadsValid(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) == s && ThreadsWeight(s) <= 500 &&
		english(s) && !xUnsafe.MatchString(strings.ReplaceAll(s, "\u200d", ""))
}

const threadsInstructions = `
For this Threads text-only post, leave all visual fields empty. Use one concrete observation and a short, unexpected angle. Write conversational English in the author's voice. Allow the thought to stand alone. Keep it under 450 characters. No hashtags, mentions, links, link teasers, cross-platform references or promises of follow-up. The source stays private in the review card. If adapting a prior draft, rewrite for this audience instead of excerpting it.`
