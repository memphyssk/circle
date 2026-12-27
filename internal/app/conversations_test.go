package app

import (
	"context"
	"github.com/local/circle/internal/editor"
	"testing"
)

type replyTestWriter func(editor.Brief) editor.Draft

func (w replyTestWriter) Write(_ context.Context, b editor.Brief) (editor.Draft, error) {
	return w(b), nil
}
func TestPersonalizeIsolatedRevision(t *testing.T) {
	skipLegacyContract(t)
	for _, manual := range []bool{true, false} {
		r, p := socialRig(t, "reply")
		r.st.Settings.AIKey = "fake"
		r.st.Real.Samples = "unrelated"
		original := r.st.Real.Cards[0]
		called := false
		w := replyTestWriter(func(b editor.Brief) editor.Draft {
			called = true
			if b.Kind != "reply" || b.Summary != original.Target || b.Previous != "" || len(b.Samples) > 0 {
				t.Fatal("bad context")
			}
			if manual {
				p.Body = "I already edited this."
				r.do(t, "edit", p)
			}
			return editor.Draft{Body: "Start by testing the keyboard shortcut."}
		})
		if err := r.personalize(context.Background(), r.clock, r.st.Settings, w); err != nil {
			t.Fatal(err)
		}
		c := r.check(t, "review", 0)
		if !called || c.Rev != 2 || c.Profile != original.Profile || c.URL != original.URL || manual && c.Body != p.Body || !manual && c.Body != "Start by testing the keyboard shortcut." {
			t.Fatal("wrong edit")
		}
		r.reject(t, "approve", p)
	}
}
