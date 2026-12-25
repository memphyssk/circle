package creative

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/local/circle/internal/meme"
)

const model = "muse_video_2_0"

// Keep the same direction for quotes and paid jobs, including edits and
// scenes saved before the writer learned the current style.
func musePrompt(scene string, ref meme.Reference) string {
	return "Six-second observational live-action meme. Use dry sarcasm only when natural. Film this specific moment once. " + strconv.Quote(scene) +
		" The script controls what happens. Borrow only compatible framing cues from this reference. " + ref.Direction + " " + ref.ShotPlan() +
		" Keep the visible goal and obstacle clear on a phone without a caption outside the video. Original adults, available light, casual wardrobe, real room sound. Preserve people and props across the shot. Leave space in the final second. " +
		"Use a short exchange or a simple caption only if scripted. No added dialogue or explanatory punchline. No mugging, knowing glances into the lens, forced reactions, staged chaos, dramatic zooms, celebrities, recognizable characters, music, cartoons, CGI or logos."
}

var jobID = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var accountErr = errors.New("Check the Higgsfield creator sign-in and selected workspace on this Mac.")
var jobErr = errors.New("Could not verify the Muse job. Check Higgsfield history before starting another generation.")

// Run the official client with its own creator login, never with the
// developer API secret. A desktop operation may not supply a binary, URL,
// workspace, model, input file or additional flags.
func hf(ctx context.Context, out any, args ...string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return accountErr
	}
	exe := filepath.Join(home, "Library/Application Support/Circle/Tools/higgsfield")
	if _, err := os.Stat(exe); err != nil {
		exe = "/opt/homebrew/bin/higgsfield"
		if _, err := os.Stat(exe); err != nil {
			exe = "/usr/local/bin/higgsfield"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	raw, e := exec.CommandContext(ctx, exe, append(args, "--json")...).Output()
	if e != nil || len(raw) > 2<<20 || json.Unmarshal(raw, out) != nil {
		return accountErr
	}
	return nil
}
func Estimate(ctx context.Context, prompt, approved, reference string) (any, error) {
	ref, ok := meme.Find(reference)
	if !ok {
		return nil, errors.New("Choose a meme reference before generating a video.")
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len([]rune(prompt)) > meme.SceneLimit || strings.IndexFunc(prompt, unicode.IsControl) >= 0 ||
		strings.HasPrefix(prompt, "-") || strings.ContainsAny(prompt, "@<>") || strings.Contains(prompt, "://") {
		return nil, errors.New("Use one scene of up to 1,200 characters without links, handles or line breaks.")
	}
	args := []string{model, "--mode", "generate", "--duration", "6", "--aspect_ratio", "16:9", "--prompt", musePrompt(prompt, ref)}
	var quote struct{ Credits float64 }
	if err := hf(ctx, &quote, append([]string{"generate", "cost"}, args...)...); err != nil {
		return nil, err
	}
	if quote.Credits <= 0 || quote.Credits > 100 {
		return nil, errors.New("Check the generation price in Higgsfield.")
	}
	if approved == "" {
		return quote.Credits, nil
	}
	n, e := strconv.ParseFloat(approved, 64)
	if e != nil || n != quote.Credits {
		return nil, errors.New("The price changed. Refresh the estimate before generating.")
	}
	var ids []string
	if hf(ctx, &ids, append([]string{"generate", "create"}, args...)...) != nil || len(ids) != 1 || !jobID.MatchString(ids[0]) {
		return nil, jobErr
	}
	return ids[0], nil
}

type Result struct{ Status, Video string }

func Status(ctx context.Context, id string) (Result, error) {
	var r struct {
		ID, Status string
		Model      string `json:"job_type"`
		URL        string `json:"result_url"`
	}
	if !jobID.MatchString(id) || hf(ctx, &r, "generate", "get", id) != nil || r.ID != id || r.Model != model {
		return Result{}, jobErr
	}
	switch r.Status {
	case "completed":
		u, e := url.Parse(r.URL)
		if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !(strings.HasSuffix(u.Hostname(), ".higgsfield.ai") || u.Host == "d8j0ntlcm91z4.cloudfront.net") || !strings.HasSuffix(u.Path, ".mp4") {
			return Result{}, jobErr
		}
		data, e := Movie(ctx, r.URL)
		if e != nil {
			return Result{}, e
		}
		return Result{Status: "ready", Video: data}, nil
	case "failed", "canceled", "cancelled", "nsfw", "rejected", "error", "blocked":
		return Result{Status: "failed"}, nil
	case "queued", "pending", "in_progress", "processing", "created", "submitted", "waiting", "running":
		return Result{Status: "working"}, nil
	default:
		return Result{}, jobErr
	}
}

// Only calls received directly on the desktop's private input pipe can
// reach the CLI. Background server messages cannot spend creator credits.
func Local(method string) bool {
	switch method {
	case "giphySearch", "giphyClip", "museEstimate", "museCreate", "museStatus", "napkinEstimate", "napkinCreate", "napkinStatus":
		return true
	}
	return false
}
func Call(ctx context.Context, method string, live, allow bool, text, data, reference string) (any, error) {
	if !live {
		return nil, errors.New("Choose the live workspace first.")
	}
	switch method {
	case "giphySearch":
		return Search(ctx, text)
	case "giphyClip":
		return Clip(ctx, text)
	}
	return nil, errors.New("Media generation is paused. Choose an existing GIPHY meme.")
}
