package app

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// The local record contains shape measurements and a fixed vocabulary of edit
// types. It never duplicates the author's draft, feedback, names, or links.
type VoiceLog struct {
	Edits      map[string]voiceEdit
	ReplyEdits map[string]voiceEdit `json:",omitempty"`
}
type voiceShape struct {
	Words, Paragraphs int
	Question          bool
}
type voiceEdit struct {
	Base        voiceShape
	Original    string // digest used to detect text edits independently of scheduling, etc.
	Accepted    bool
	When        int64
	Preferences []string
}
type voicePreference struct {
	Label string
	Count int
}
type voiceSummary struct {
	Samples, Skipped, MedianWords, SentenceWords, QuestionEnds, FirstPerson int
	Edits                                                                   int
	Confidence                                                              string
	Preferences                                                             []voicePreference
}

var (
	voiceWords    = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}\p{N}]+)*`)
	voiceFirst    = regexp.MustCompile(`(?i)\b(i|we|my|our|me|us)\b`)
	voiceEnglish  = regexp.MustCompile(`(?i)\b(the|you|we|i|it|is|are|who|why|that|for|my|to|but|your|here|this|with|when|a|about|from|in|and|how|if|where|did|can|of|have|what|every|our|on|do|does)\b`)
	voiceReject   = regexp.MustCompile(`(?im)^\s*(?:from:|to:|subject:|on .+ wrote:|-----+\s*forwarded|reposted\b|rt @|shared a post|reshared\b)`)
	voiceBoundary = regexp.MustCompile(`[.!?]+(?:\s+|$)|\n+`)
	voiceRuleSet  = []struct {
		label string
		exp   *regexp.Regexp
	}{
		{"Keep posts concise", regexp.MustCompile(`\b(shorter|shorten|concise|cut it down|less wordy|more brief|trim it)\b`)},
		{"Use one paragraph", regexp.MustCompile(`\b(one|single|1) paragraph\b`)},
		{"End with a statement", regexp.MustCompile(`\b((no|without|remove|drop|lose|avoid|cut) (a |the )?(closing |final |last )?questions?|end with a statement)\b`)},
		{"Use plain language", regexp.MustCompile(`\b(less corporate|simpler language|plain english|no jargon|avoid jargon|more conversational|less formal)\b`)},
		{"Use dry humor", regexp.MustCompile(`\b(more sarcastic|more sarcasm|dry humo[u]?r|more ironic|funnier|more witty|wittier)\b`)},
		{"Include a concrete example", regexp.MustCompile(`\b(add|give|include|use) (a |an )?(concrete |specific |practical |real )?example\b`)},
	}
	voiceNegated = regexp.MustCompile(`\b(don't|do not|not|never|stop|less sarcastic)\b`)
)

func voiceText(body string) string {
	return strings.TrimSpace(authorWords(body))
}
func voiceShapeOf(text string) voiceShape {
	return voiceShape{len(voiceWords.FindAllString(text, -1)), len(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' })), strings.HasSuffix(text, "?")}
}

// Count approved changes independently for original posts and public replies.
// Returning to review retracts a vote. Private correspondence is excluded.
func (b *Board) recordVoice(now time.Time) {
	b.recordNetworkVoice(now, "", &b.Voice)
	b.recordNetworkVoice(now, "x", &b.XVoice)
}
func (b *Board) recordNetworkVoice(now time.Time, network string, log *VoiceLog) {
	if log.Edits == nil {
		log.Edits = map[string]voiceEdit{}
	}
	if log.ReplyEdits == nil {
		log.ReplyEdits = map[string]voiceEdit{}
	}
	b.learnEdits(now, network, log.Edits, false)
	b.learnEdits(now, network, log.ReplyEdits, true)
}

func (b *Board) learnEdits(now time.Time, network string, records map[string]voiceEdit, replies bool) {
	for key, e := range records {
		if now.Sub(time.UnixMilli(e.When)) > 90*24*time.Hour || (!e.Accepted && day(time.UnixMilli(e.When).In(now.Location())) != day(now)) {
			delete(records, key)
		}
	}
	for _, c := range b.Cards {
		if c.Network != network || c.ID == "" || c.Day != day(now) {
			continue
		}
		if replies && (c.Kind != "reply" && c.Kind != "comment" || c.Amplify != nil || c.Manual) || !replies && c.Kind != "post" {
			continue
		}
		e, known := records[c.ID]
		switch c.Status {
		case "denied":
			delete(records, c.ID)
		case "review":
			if !known {
				text := voiceText(c.Body)
				e = voiceEdit{Base: voiceShapeOf(text), Original: digest([]byte(text)), When: now.UnixMilli()}
			}
			e.Accepted = false
			e.Preferences = nil
			records[c.ID] = e
		case "approved", "simulated":
			if !known || e.Accepted {
				continue
			}
			text := voiceText(c.Body)
			if c.Rev < 2 || text == "" || digest([]byte(text)) == e.Original {
				continue
			}
			current := voiceShapeOf(text)
			feedback := strings.ReplaceAll(strings.ToLower(c.Feedback), "’", "'")
			if voiceNegated.MatchString(feedback) {
				feedback = ""
			}
			for i, rule := range voiceRuleSet {
				match := rule.exp.MatchString(feedback)
				switch i {
				case 0:
					match = current.Words < e.Base.Words && (match || current.Words*4 <= e.Base.Words*3 && e.Base.Words-current.Words >= 8)
				case 1:
					match = current.Paragraphs == 1 && (match || e.Base.Paragraphs > 1)
				case 2:
					match = !current.Question && (match || e.Base.Question)
				}
				if match {
					e.Preferences = append(e.Preferences, rule.label)
				}
			}
			e.Accepted = true
			e.When = now.UnixMilli()
			records[c.ID] = e
		}
	}
}

func voiceMedian(a []int) int {
	if len(a) == 0 {
		return 0
	}
	sort.Ints(a)
	return (a[(len(a)-1)/2] + a[len(a)/2] + 1) / 2
}

func (b *Board) voiceReport() voiceSummary {
	r := voiceSummary{Confidence: "No samples"}
	seen := map[string]bool{}
	var sizes, lengths []int
	for _, raw := range strings.Split(strings.ReplaceAll(b.Samples, "\r\n", "\n"), "\n\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		clean := voiceText(raw)
		normalized := strings.ToLower(strings.Join(strings.Fields(clean), " "))
		letters, latin := 0, 0
		for _, ch := range clean {
			if unicode.IsLetter(ch) {
				letters++
				if unicode.Is(unicode.Latin, ch) {
					latin++
				}
			}
		}
		shape := voiceShapeOf(clean)
		if voiceReject.MatchString(raw) || seen[normalized] || shape.Words < 5 || latin*10 < letters*9 || !voiceEnglish.MatchString(clean) {
			r.Skipped++
			continue
		}
		seen[normalized] = true
		sizes = append(sizes, shape.Words)
		for _, sentence := range voiceBoundary.Split(clean, -1) {
			if n := len(voiceWords.FindAllString(sentence, -1)); n > 0 {
				lengths = append(lengths, n)
			}
		}
		r.Samples++
		if shape.Question {
			r.QuestionEnds++
		}
		if voiceFirst.MatchString(clean) {
			r.FirstPerson++
		}
	}
	r.MedianWords = voiceMedian(sizes)
	r.SentenceWords = voiceMedian(lengths)
	switch {
	case r.Samples >= 12:
		r.Confidence = "High"
	case r.Samples >= 5:
		r.Confidence = "Moderate"
	case r.Samples > 0:
		r.Confidence = "Low"
	}
	counts := map[string]int{}
	for _, e := range b.Voice.Edits {
		if e.Accepted {
			r.Edits++
			for _, label := range e.Preferences {
				counts[label]++
			}
		}
	}
	for _, rule := range voiceRuleSet {
		if n := counts[rule.label]; n >= 2 {
			r.Preferences = append(r.Preferences, voicePreference{rule.label, n})
		}
	}
	return r
}

// Only measurements and predefined rule names enter the style prompt.
// Explicit preferences come first and keep the provider's entire text budget.
func (b *Board) voiceStyle(style string) string {
	r := b.voiceReport()
	var hints []string
	if r.Samples >= 5 {
		hints = append(hints, fmt.Sprintf("In %d original samples the median is %d words per sample and %d per sentence. %d close with a question. %d use first person.", r.Samples, r.MedianWords, r.SentenceWords, r.QuestionEnds, r.FirstPerson))
	}
	for _, p := range r.Preferences {
		label := p.Label
		if label == "End with a statement" {
			label += " (no question at the end)"
		}
		hints = append(hints, label+".")
	}
	if len(hints) == 0 {
		return style
	}
	return clip(style+"\nUse the following tendencies only when consistent with the author's explicit preferences. "+strings.Join(hints, " "), 1200)
}

// The same account analysis and voice samples inform both. Only approved
// reply edits influence reply-specific preferences. Never pass raw edits.
func (b *Board) replyStyle(voice *Board, network, base string) string {
	examples := &Board{Samples: voice.Samples}
	s := b.authorStyle(examples, network, base)
	learned := &Board{Voice: VoiceLog{Edits: voice.Voice.ReplyEdits}}
	hints := strings.ReplaceAll(learned.voiceStyle(""), "Keep posts concise", "Keep replies concise")
	if hints != "" {
		s += "\nFor replies only. " + strings.TrimSpace(hints)
	}
	return s
}
