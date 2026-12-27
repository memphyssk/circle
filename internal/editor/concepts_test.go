package editor

import (
	"testing"
)

func TestCreativeSelection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestCreativeSelection")
}
func TestFilmCriticVeto(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFilmCriticVeto")
}

func TestFilmPreviewChecksBlindThenExact(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFilmPreviewChecksBlindThenExact")
}

func TestFilmOnlyRejectsWrongMedium(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFilmOnlyRejectsWrongMedium")
}

func TestGiphyOnlyWriter(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestGiphyOnlyWriter")
}

func TestGiphyFrameChoice(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestGiphyFrameChoice")
}
