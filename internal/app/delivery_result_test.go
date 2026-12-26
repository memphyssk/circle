package app

import "testing"

func TestDeliveryResultStatusKeepsAgentFailuresRecoverable(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"confirmed", "confirmed"},
		{"error", "failed"},
		{"failed", "failed"},
		{"unknown", "unknown"},
		{"partial", "partial"},
		{"", "unknown"},
	} {
		if got := deliveryResultStatus(tc.in); got != tc.want {
			t.Fatalf("deliveryResultStatus(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestErrorDeliveryNeedsReview(t *testing.T) {
	if !(Card{Status: "error"}).needsDeliveryCheck() {
		t.Fatal("agent error must remain in the delivery recovery queue")
	}
}
