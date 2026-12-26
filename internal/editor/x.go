package editor

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// XWeight measures the link-free body visible in the review card. Emoji
// sequences are counted per rune, so the estimate can be conservative. The
// optional URL is sent in its own reply and never consumes this budget.
func XWeight(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r <= 0x10ff, r >= 0x2000 && r <= 0x200d,
			r >= 0x2010 && r <= 0x201f, r >= 0x2032 && r <= 0x2037:
			n++
		default:
			n += 2
		}
	}
	return n
}

var xUnsafe = regexp.MustCompile(`(?i)@|(?:https?|ftp):|www\.|[\p{L}\p{N}-]+\.[\p{L}]{2,}|[<>]|[\x00-\x09\x0b-\x1f\x7f]|\p{Cf}`)

// XValid applies to the final post or reply, including manual edits.
func XValid(s string) bool {
	return s != "" && utf8.ValidString(s) && strings.TrimSpace(s) == s &&
		XWeight(s) <= 280 && english(s) &&
		!xUnsafe.MatchString(strings.ReplaceAll(s, "\u200d", ""))
}

// XSource checks a URL-only author reply separately from XValid.
func XSource(s string) bool {
	if s == "" || strings.Contains(s, "@") || sourceURL(s) != s {
		return false
	}
	// The browser also rejects an explicit empty port ("host:/path").
	host := strings.TrimPrefix(s, "https://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	return !strings.ContainsRune(host, ':')
}

const xInstructions = `
Write for X. Keep the body under 240 characters to leave room within the 280 weighted character limit. Express one idea in plain English. Use the supplied X writing examples to match the author's pace, sentence length and use of questions. For an original post make the first sentence stand alone. Give the image its own visual joke. Any source link will go in the author's own reply. For a comment, respond to a specific point in one or two short sentences. Skip boilerplate praise, handles, hashtags, link teasers and thread numbering.`

func localXPost(a angle, request string, samples []string) string {
	brief, questions := 0, 0
	for _, sample := range samples {
		if XWeight(sample) <= 130 {
			brief++
		}
		if strings.HasSuffix(sample, "?") {
			questions++
		}
	}
	noQuestion := strings.Contains(request, "no question") || strings.Contains(request, "remove the question")
	short := strings.Contains(request, "short") || strings.Contains(request, "concise") ||
		len(samples) >= 2 && brief*2 > len(samples)
	if short || noQuestion || len(samples) >= 3 && questions == 0 {
		return a.xPoint
	}
	join := "\n\n"
	if strings.Contains(request, "one paragraph") {
		join = " "
	}
	return a.xPoint + join + a.xQuestion
}

func localXReply(b Brief) Draft {
	// The status text is more useful than a label containing an author's name.
	text := strings.TrimSpace(b.Summary)
	if text == "" {
		text = b.Title
	}
	a := pickAngle(Brief{Title: text})
	if a.cues == "" {
		return Draft{Body: "What led you to that view?", Reason: "Open question about their viewpoint."}
	}
	body := a.xQuestion
	request := strings.ToLower(b.Style + " " + b.Feedback)
	if strings.Contains(request, "no question") || strings.Contains(request, "remove the question") {
		body = a.xPoint
	}
	return Draft{Body: body, Reason: "A short X reply based on the topic."}
}
