package editor

import (
	"regexp"
	"strings"
)

// Shared by writing and analysis prompts. Operational errors and navigation
// use their own instruction sets.
const insightStyle = "\nWrite the finding, argument or question directly. Omit editorial side notes, verification reminders, approval instructions, safety assurances, generic caveats and commentary about your process. Preserve attribution, substantive uncertainty and specific limits in the evidence."

// Keep real uncertainty ("the deadline is unconfirmed") and actual
// suggestions ("check whether users returned"). Only remove an imperative
// if it is an editorial reminder or an old template sentence.
var (
	editorialPrompt = regexp.MustCompile(`(?i)^(?:(?:note|reminder|caution):\s*)?(?:please |always |remember to |be sure to |you should |you may want to )?(?:double[- ]?check|check|read|review|verify|confirm|validate|consult|revisit|open|cross[- ]?check)\b`)
	editorialObject = regexp.MustCompile(`(?i)\b(?:(?:original|primary) (?:source|evidence|post|report|announcement|article|thread|conversation|date)\w*|source material|(?:source|context|date|details|facts?|timing|wording|availability) first|the wording and follow-up links|a connection request feels welcome|it is appropriate to contact this person|you met and check)\b`)
	editorialTiming = regexp.MustCompile(`(?i)\bbefore (?:you |any )?(?:reach|contact|approv|act|rely|us|shar|publish|react|post|congratulat|send|respond|repl|draw|connect|assum|tak)\w*\b`)
)

func editorialAside(s string) bool {
	switch strings.TrimRight(s, ".!?") {
	case "Few comparable writing samples are available", "Few original writing samples are available",
		"No interest or availability has been verified", "Record their reply before drafting",
		"Record the answer separately in Relationships", "It doesn’t establish a relationship",
		"Ask privately first", "Adjust the reply before sending if needed",
		"Personalize this reply using the original thread", "Review the text and recipient again",
		"Review the post again without the mention", "Look for a meaningful difference before acting",
		"The source may be a headline or an excerpt", "Does it actually support your strongest claim",
		"Check that they describe the same problem before connecting them",
		"Refresh your channels before interpreting the totals", "Check the next promised step",
		"Review the recipient, destination time and venue", "This request does not book a meeting",
		"Send this invitation only with the note shown below", "Apply the selected reaction only if you haven’t reacted yet":
		return true
	}
	if strings.HasPrefix(s, "Before ") || strings.HasPrefix(s, "before ") {
		_, next, _ := strings.Cut(s, ",")
		return editorialTiming.MatchString(s) && editorialPrompt.MatchString(strings.TrimSpace(next))
	}
	return editorialPrompt.MatchString(s) && (editorialObject.MatchString(s) || editorialTiming.MatchString(s))
}

// InsightText removes process copy from agent-authored notes, including saved
// notes produced before this version. Preserve the rest of the text verbatim.
func InsightText(text string) string {
	if text == "" {
		return ""
	}
	var out strings.Builder
	start, from := 0, 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '.', '?', '!':
			if i+1 < len(text) && text[i+1] > ' ' {
				continue
			}
		case '\n':
		default:
			if i+1 < len(text) {
				continue
			}
		}
		end := i + 1
		line := strings.TrimSpace(text[start:end])
		for end < len(text) && text[end] <= ' ' {
			end++
		}
		if editorialAside(line) {
			out.WriteString(text[from:start])
			from = end
		}
		i = end - 1
		start = end
	}
	if from == 0 {
		return text
	}
	out.WriteString(text[from:])
	return strings.TrimSpace(out.String())
}

func (v FeedInsight) ForDisplay() FeedInsight {
	for _, field := range []*string{&v.Summary, &v.Opinion, &v.Intent, &v.Event, &v.Sentiment, &v.Expertise,
		&v.Opportunity, &v.Angle, &v.Media, &v.Article} {
		*field = InsightText(*field)
	}
	if v.Opportunity == "" {
		v.Urgency = 0
	}
	return v
}
