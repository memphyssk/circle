package app

import (
	"context"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestReplyContextMatchesAuthorThreadAndIdentity(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestReplyContextMatchesAuthorThreadAndIdentity")
}

type stagedReplyWriter func(editor.Brief) (editor.Draft, error)

func (w stagedReplyWriter) Write(_ context.Context, b editor.Brief) (editor.Draft, error) {
	return w(b)
}

func stagedReplyRig(t *testing.T) *approvalRig {
	t.Helper()
	r := newXReaderFixture(t)
	r.st.Settings.AIKey = "fixture"
	r.st.Real.People = []Person{{Name: "Jamie", Profile: member, Star: true, Note: "Private supplier terms"}}
	r.transform = func(cmd Object, resp *Reply) {
		resp.Status = "ok"
		resp.Account = cmd["account"].(string)
		at := r.clock.Add(-time.Hour).Format(time.RFC3339)
		if resp.Account == xReaderSelf {
			resp.Items = []Observation{readerPeerItem("notification", r.clock)}
			return
		}
		resp.Items = []Observation{
			{ID: "owner", Author: "Owner", Profile: fixtureAccount, Kind: "own", Public: true, URL: fixturePost, Text: "The cost of a cold build.", Date: at},
			{ID: "comment", Author: "Jamie", Profile: member, Kind: "comment", URL: originalComment, Text: "What are the build costs?", Date: at},
		}
	}
	ctx := context.Background()
	if err := r.read(ctx, "own", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.readX(ctx, "notifications", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.st.Real.Cards) != 0 {
		t.Fatal("templates exposed on read")
	}
	return r
}

func TestStagedReplyFailureSkipAndRecovery(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestStagedReplyFailureSkipAndRecovery")
}

func TestStagedReplyStaleOrCanceled(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestStagedReplyStaleOrCanceled")
}
