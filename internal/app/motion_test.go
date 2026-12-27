package app

import (
	"testing"

	"github.com/local/circle/internal/editor"
)

func TestReviewedClipTransport(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReviewedClipTransport")
}

func idForTestScreen(it *formatItem) string {
	it.Concepts = &conceptSession{ID: id(), CreativeRound: editor.CreativeRound{
		Ideas: []editor.Concept{{Kind: "chat"}}, Reviews: []editor.Judgment{{Decision: "keep"}}, Pick: 1,
	}}
	return it.Concepts.ID
}
