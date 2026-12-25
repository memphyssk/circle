package editor

// These observation records remain transport structs for the local agent
// adapter. Their fields are passed through as evidence. No method interprets
// their meaning or selects a publishing action.
type xPublication struct {
	ID                         int
	URL, Receipt, Text, Detail string
}

type xComposer struct {
	Draft, DraftAlternate             *string
	DraftLinks                        []struct{ Label, Destination, Expanded string }
	EnteredByCircle, Truncated, Video bool
	Insertions                        int
	MediaWording
	Own, Candidates, Leads []xPublication
	Links                  []string
	Parent                 struct{ URL, Profile, Text, Form, FormLabels, FormLinks string }
}

// Compatibility helper retained for fixtures that exercise evidence decoding.
// Publishing decisions are made by Device.PlanPublish.
func (e xComposer) checkDraft(*PublishBrief) string { return "" }
