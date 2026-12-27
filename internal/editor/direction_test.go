package editor

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestDirectionLocal(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDirectionLocal")
}

func TestDirectionWriterRoutes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDirectionWriterRoutes")
}

func TestDirectionStrictResult(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDirectionStrictResult")
}

func TestDirectionThreadValidation(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestDirectionThreadValidation")
}

func TestDirectionNoInvalidInputCalls(t *testing.T) {
	a := OpenAI{Key: "fixture", transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })}
	for _, instr := range []string{"", "   ", strings.Repeat("🎙", 1501), "one\x00two"} {
		if _, e := a.Interpret(context.Background(), instr, "post", ""); !errors.Is(e, errDirectionInput) {
			t.Fatal(e)
		}
	}
	if _, e := a.RewriteThread(context.Background(), Brief{}, nil); !errors.Is(e, errThreadDraft) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := a.Interpret(ctx, "shorter", "post", ""); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := a.RewriteThread(ctx, Brief{}, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
