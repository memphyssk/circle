package app

import (
	"context"
	"testing"

	"github.com/local/circle/internal/editor"
)

type replyTestWriter func(editor.Brief) editor.Draft

func (w replyTestWriter) Write(_ context.Context, b editor.Brief) (editor.Draft, error) {
	return w(b), nil
}
func TestPersonalizeIsolatedRevision(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPersonalizeIsolatedRevision")
}
