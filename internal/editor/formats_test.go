package editor

import (
	"testing"
)

func TestLocalFormatCoverage(t *testing.T) {
	for _, net := range []string{"", "x"} {
		for _, f := range Formats {
			b := FormatBrief{Format: f.ID, Network: net, Topic: "AI code review", Evidence: []string{"Interview on testing", "Build a better release"}}
			d := LocalFormat(b)
			if err := d.Validate(f.ID, net); err != nil {
				t.Errorf("%s %s %v", net, f.ID, err)
			}
		}
	}
}
func TestFormatWriter(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFormatWriter")
}

var testStory = storyBeats{"A clerk feeds an approval form into an automatic stamp.", "A tiny hatch opens for a supervisor.", "The supervisor stamps the machine itself."}

func TestMuseSceneInstructions(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestMuseSceneInstructions")
}

func TestPublicFormatVoiceAndPunctuation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicFormatVoiceAndPunctuation")
}

func TestPlanMemeChoiceAndRejection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPlanMemeChoiceAndRejection")
}

func TestDetailedMemeDirection(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDetailedMemeDirection")
}

func TestJokeRequiresPhysicalPayoff(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestJokeRequiresPhysicalPayoff")
}
