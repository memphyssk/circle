package editor

import (
	"testing"
)

func testEditorialInput() EditorialInput {
	return EditorialInput{Budget: 2, Slots: []EditorialSlot{{Platform: "linkedin", Remaining: 1}, {Platform: "x", Remaining: 1}},
		Preferences: "Prefer understated humor.", Recent: []string{"Public LinkedIn. Earlier release. demo_credential"},
		Stories: []EditorialStory{
			{ID: 1, Title: "A chip shortage", Summary: "A new production line. https://example.org/a", Platforms: []string{"linkedin"}},
			{ID: 2, Title: "Pricing change", Summary: "Subscription prices double", Platforms: []string{"linkedin", "x"}},
		}}
}

func TestSelectStoriesRoutes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSelectStoriesRoutes")
}

func TestSelectStoriesOutOfScope(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestSelectStoriesOutOfScope")
}
