package creative

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const napkinModel = "gpt_image_2_6"
const napkinStyle = `Produce one square photorealistic overhead snapshot of a genuine lunch-break sketch. A single slightly skewed square of warm white paper cocktail napkin fills about 93% of the frame on a dark walnut cafe table. All four edges visible, narrow embossed dotted border, a couple of soft creases, tiny paper fibres, uneven corners. A faint partial coffee ring in one unused corner. Soft side daylight. No hands, props or branding. The writing is the hero. An actual person's quick, slightly slanted dark navy ballpoint handwriting with natural variations in spacing, pen pressure and baselines. Simple rough pen doodles, a few loose hand-drawn arrows and one red pen circle around the crucial result. Legible, charmingly imperfect, lots of breathing room. No typeset text, neat digital lettering, infographic cards, logos, cartoons or polished brush lettering. Keep every line large and legible at phone size, even the smallest. Preserve all digits, math symbols, spelling and punctuation EXACTLY. There are exactly FOUR handwritten groups in reading order. Never draw instructions, labels, quotation marks, signatures, or extra text. Integrate the four groups with the suggested doodle. End on the final line with visual emphasis. `

func napkinPrompt(words, sketch string) (string, error) {
	if len(strings.Split(words, "\n")) != 4 || len([]rune(words)) > 160 || len([]rune(sketch)) > 240 || strings.ContainsAny(words+sketch, "@<>") || strings.Contains(words+sketch, "://") {
		return "", errNapkin
	}
	for _, line := range append(strings.Split(words, "\n"), sketch) {
		if strings.TrimSpace(line) == "" || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			return "", errNapkin
		}
	}
	return napkinStyle + "\nDrawing direction only (do not write this): " + sketch + "\nWrite only these four groups, each once:\n" + words, nil
}

var errNapkin = errors.New("Check the four napkin lines and the drawing direction.")
var errImageJob = errors.New("Could not verify this still image. Check Higgsfield history before trying again.")

func napkinOrder(ctx context.Context, words, sketch, approved string) (any, error) {
	prompt, err := napkinPrompt(words, sketch)
	if err != nil {
		return nil, err
	}
	args := []string{napkinModel, "--aspect_ratio", "1:1", "--resolution", "1k", "--quality", "high", "--output_format", "png", "--prompt", prompt}
	var quote struct{ Credits float64 }
	if err = hf(ctx, &quote, append([]string{"generate", "cost"}, args...)...); err != nil {
		return nil, err
	}
	if !(quote.Credits > 0 && quote.Credits <= 100) {
		return nil, errImageJob
	}
	if approved == "" {
		return quote.Credits, nil
	}
	n, err := strconv.ParseFloat(approved, 64)
	if err != nil || n != quote.Credits {
		return nil, errors.New("The image price changed. Check the credit cost again.")
	}
	var ids []string
	if hf(ctx, &ids, append([]string{"generate", "create"}, args...)...) != nil || len(ids) != 1 || !jobID.MatchString(ids[0]) {
		return nil, errImageJob
	}
	return ids[0], nil
}

type napkinResult struct{ Status, Image string }

func napkinStatus(ctx context.Context, id string) (napkinResult, error) {
	var r struct {
		ID, Status string
		Model      string `json:"job_type"`
		URL        string `json:"result_url"`
	}
	if !jobID.MatchString(id) || hf(ctx, &r, "generate", "get", id) != nil || r.ID != id || r.Model != napkinModel {
		return napkinResult{}, errImageJob
	}
	switch r.Status {
	case "completed":
		u, e := url.Parse(r.URL)
		if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || !(strings.HasSuffix(u.Hostname(), ".higgsfield.ai") || u.Host == "d8j0ntlcm91z4.cloudfront.net") {
			return napkinResult{}, errImageJob
		}
		data, e := read(ctx, r.URL, 12<<20)
		if e != nil {
			return napkinResult{}, e
		}
		b, e := squarePNG(data)
		if e != nil {
			return napkinResult{}, e
		}
		return napkinResult{"ready", base64.StdEncoding.EncodeToString(b)}, nil
	case "failed", "canceled", "cancelled", "nsfw", "rejected", "error", "blocked":
		return napkinResult{Status: "failed"}, nil
	case "queued", "pending", "in_progress", "processing", "created", "submitted", "waiting", "running":
		return napkinResult{Status: "working"}, nil
	}
	return napkinResult{}, errImageJob
}

func squarePNG(raw []byte) ([]byte, error) {
	cfg, kind, e := image.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width != cfg.Height || cfg.Width < 512 || cfg.Width > 4096 {
		return nil, errImageJob
	}
	img, _, e := image.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, errImageJob
	}
	if kind == "png" && cfg.Width == 1024 && len(raw) <= 5<<20 {
		return raw, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return nil, errImageJob
	}
	return buf.Bytes(), nil
}
