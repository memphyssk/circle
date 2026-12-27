package editor

import (
	"testing"
)

func TestPublicVoiceAtWriterBoundary(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicVoiceAtWriterBoundary")
}

func TestWriterCanPassAndCannotCopyEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestWriterCanPassAndCannotCopyEvidence")
}

func TestPublicPunctuation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicPunctuation")
}
