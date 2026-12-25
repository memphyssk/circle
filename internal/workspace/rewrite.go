package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/local/circle/internal/editor"
)

// This method ends on the Mac. It produces only a preview, with no tool
// channel or delivery authority. Saving goes through the normal edit RPC.
type wording struct {
	Network, Kind, Text, Feedback, Samples string
}

var errWording = errors.New("Apple Intelligence couldn't prepare this wording. Try a shorter direction or use Revise draft.")
var errWordingResult = errors.New("The suggestion was unchanged or failed a wording check. Try another direction.")
var figure = regexp.MustCompile(`\p{N}+(?:[.,]\p{N}+)*(?:%|[xX])?`)
var unsafeCopy = regexp.MustCompile(`(?i)@|＠|#|(?:https?|ftp):|www\.|[\p{L}\p{N}-]+\.[\p{L}]{2,}|[<>]|[\x00-\x09\x0b-\x1f\x7f]|\p{Cf}`)

func (r wording) valid() bool {
	return (r.Network == "linkedin" || r.Network == "x") && (r.Kind == "post" || r.Kind == "comment") &&
		strings.TrimSpace(r.Text) != "" && strings.TrimSpace(r.Feedback) != "" &&
		utf8.RuneCountInString(r.Text) <= 3000 && utf8.RuneCountInString(r.Feedback) <= 1500 &&
		utf8.RuneCountInString(r.Samples) <= 1600
}

func (r wording) check(body string) bool {
	if body == "" || body == strings.TrimSpace(r.Text) || !utf8.ValidString(body) ||
		unsafeCopy.MatchString(strings.ReplaceAll(body, "\u200d", "")) ||
		strings.HasPrefix(body, "\"") || strings.HasPrefix(body, "“") {
		return false
	}
	// A changed measurement can reverse the argument in an otherwise
	// plausible rewrite. Leave factual edits to the owner.
	if strings.Join(figure.FindAllString(body, -1), " ") != strings.Join(figure.FindAllString(r.Text, -1), " ") {
		return false
	}
	if r.Network == "x" {
		return editor.XValid(body)
	}
	return utf8.RuneCountInString(body) <= 3000 && (r.Kind != "comment" || utf8.RuneCountInString(body) <= 1250)
}

func rewriteOnMac(ctx context.Context, model string, r wording) (string, error) {
	if model == "" || !r.valid() {
		return "", errWording
	}
	input, err := json.Marshal(r)
	if err != nil || len(input) > 65536 {
		return "", errWording
	}
	ctx, stop := context.WithTimeout(ctx, 45*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, model, "--rewrite")
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err != nil || len(out) > 16384 {
		return "", errWording
	}
	body := strings.TrimSpace(string(out))
	if !r.check(body) {
		return "", errWordingResult
	}
	return body, nil
}
