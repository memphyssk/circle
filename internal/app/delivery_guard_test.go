package app

import (
	"testing"
)

// Simulate a local decision while a real approved image is being chunked.
// Send deliberately goes through the normal command and storage paths.
type withdrawingBrowser struct {
	r        *approvalRig
	decision Params
	changed  bool
	err      error
}

func (b *withdrawingBrowser) Send(v any) error {
	if err := b.r.Send(v); err != nil {
		return err
	}
	if !b.changed && v.(Object)["type"] == "attachment" {
		b.changed = true
		_, b.err = b.r.Handle("amplifyConsent", b.decision)
	}
	return b.err
}
func TestWithdrawPermissionDuringAttachment(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestWithdrawPermissionDuringAttachment")
}
func TestDirectEditOnlyPhoneAndMac(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDirectEditOnlyPhoneAndMac")
}
func TestDemoLinkedInDraftAccountIsolated(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDemoLinkedInDraftAccountIsolated")
}
