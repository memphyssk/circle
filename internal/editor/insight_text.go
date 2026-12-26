package editor

// Shared by writing and analysis prompts. Operational errors and navigation
// use their own instruction sets.
const insightStyle = "\nWrite the finding, argument or question directly. Omit editorial side notes, verification reminders, approval instructions, safety assurances, generic caveats and commentary about your process. Preserve attribution, substantive uncertainty and specific limits in the evidence."

// Keep real uncertainty ("the deadline is unconfirmed") and actual
// suggestions ("check whether users returned"). Only remove an imperative
// if it is an editorial reminder or an old template sentence.
// InsightText is a compatibility hook for callers that display agent output.
// The connected agent owns wording and whether a sentence is useful. Native
// code must not remove, reorder or reinterpret its observation.
func InsightText(text string) string {
	return text
}

func (v FeedInsight) ForDisplay() FeedInsight {
	for _, field := range []*string{&v.Summary, &v.Opinion, &v.Intent, &v.Event, &v.Sentiment, &v.Expertise,
		&v.Opportunity, &v.Angle, &v.Media, &v.Article} {
		*field = InsightText(*field)
	}
	return v
}
