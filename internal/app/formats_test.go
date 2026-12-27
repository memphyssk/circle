package app

import (
	"context"
	"testing"

	"github.com/local/circle/internal/editor"
)

func TestFormatStudio(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFormatStudio")
}
func TestManualAndDailyFormats(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestManualAndDailyFormats")
}

func TestDailyFormatSubjectUsesCurrentPublicEvidence(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDailyFormatSubjectUsesCurrentPublicEvidence")
}

func TestFormatAdjustKeepsResearchOutsidePublishedText(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestFormatAdjustKeepsResearchOutsidePublishedText")
}

func TestDailyFormatSkipsUnsupportedSubject(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	r.st.Real.Cards = nil
	r.st.Real.Formats = FormatLog{Daily: true}
	r.st.Settings.Account = fixtureAccount
	r.st.Settings.Posts = 1
	r.st.Settings.AIKey = "fixture"
	r.st.Real.Items = nil
	// A title containing a handle is ineligible as public research terms.
	// The automatic format should yield its slot without calling the writer.
	r.st.Real.News = []editor.Story{{Title: "Update from @somebody", Source: "Fixture", URL: "https://example.org/blocked", Published: r.now()}}
	if len(r.st.Real.formatState(r.now()).Sources) != 1 {
		t.Fatal("missing public news source")
	}
	if err := r.dailyFormat(context.Background(), r.now()); err != nil || len(r.st.Real.Cards) != 0 || len(r.st.Real.Formats.Items) != 0 || r.busy["formats"] {
		t.Fatal("unresearched format surfaced or blocked other drafts", err)
	}
}
