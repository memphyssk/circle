package sources

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

type feedTransport func(*http.Request) *http.Response

func (f feedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := f(req)
	resp.Request = req
	return resp, nil
}

func feedResponse(kind, body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1}
}

func feedLocation(location string) *http.Response {
	resp := feedResponse("text/html", "")
	resp.StatusCode = 302
	resp.Header.Set("Location", location)
	resp.Header.Set("Set-Cookie", "session=not-for-forwarding")
	return resp
}

func feedPNG(t *testing.T, w, h int, seed uint8) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.SetRGBA(0, 0, color.RGBA{R: seed, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestEnrichFeedArticleRedirectCaptionsAndMedia(t *testing.T) {
	const page = `<!doctype html><html><head><title>Title &amp; evidence</title>
		<meta property="og:image" content="/images/graph">
		<meta property="og:description" content="description only"></head><body>
		<nav>Unrelated</nav><main>Unrelated intro<article>
		<h1>Launch findings</h1>
		<p>Forty teams deployed <strong>three</strong> new models this week.</p>
		<div hidden>Unrelated</div><div style="display: none">Unrelated</div>
		<aside>Unrelated</aside><script>Unrelated</script>
		<video controls><track kind="captions" src="fr.vtt" srclang="fr">
		<track kind="subtitles" src="en.vtt" srclang="en"></video>
		</article></main><footer>Unrelated</footer></body></html>`
	const vtt = "WEBVTT\n\n00:00:00.001 --> 00:00:01.100\n<v Speaker>Demo &amp; results</v>\n\n2\n00:00:01.200 --> 00:00:02.300\nDemo &amp; results\n"
	graph := feedPNG(t, 1800, 900, 12)
	transport := feedTransport(func(req *http.Request) *http.Response {
		for _, h := range []string{"Authorization", "Cookie", "Referer", "Proxy-Authorization"} {
			if req.Header.Get(h) != "" {
				t.Errorf("unexpected %s", h)
			}
		}
		if _, ok := req.Context().Deadline(); !ok {
			t.Error("unbounded fetch")
		}
		switch req.URL.String() {
		case "https://t.co/a1":
			return feedLocation("https://lnkd.in/abc")
		case "https://lnkd.in/abc":
			return feedLocation("https://news.example/2026/item?id=84&utm_ref=private#extra")
		case "https://news.example/2026/item?id=84":
			return feedResponse("text/html; charset=UTF-8", page)
		case "https://news.example/2026/en.vtt":
			return feedResponse("text/vtt", vtt)
		case "https://news.example/images/graph":
			return feedResponse("image/png", graph)
		default:
			t.Errorf("unexpected network target %q", req.URL)
			return feedResponse("text/plain", "")
		}
	})
	out := enrichFeed(context.Background(), transport, []string{"https://t.co/a1", "https://t.co/a1#duplicate"}, nil)
	if out.Failed != 0 || len(out.Articles) != 1 || len(out.Images) != 1 {
		t.Fatalf("got %d failures, %d articles and %d images", out.Failed, len(out.Articles), len(out.Images))
	}
	const want = "Title & evidence\nhttps://news.example/2026/item?id=84\nLaunch findings Forty teams deployed three new models this week.\nTranscript\nDemo & results"
	if out.Articles[0] != want {
		t.Fatalf("extracted %q", out.Articles[0])
	}
	payload, ok := strings.CutPrefix(out.Images[0], "data:image/jpeg;base64,")
	if !ok || len(out.Images[0]) > 1_500_000 {
		t.Fatal("invalid image format or size")
	}
	b, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 1440 || cfg.Height != 720 {
		t.Fatal(cfg, err)
	}
}

func TestEnrichFeedRejectsUnsafeTargetsAndRedirects(t *testing.T) {
	unsafe := []string{
		"http://news.example/article", "https://localhost/a", "https://127.0.0.1/a",
		"https://[::1]/a", "https://news.local/private", "https://a.internal/", "https://news.example:8443/path",
		"https://user:pass@news.example/page", "https://reader.example/%75nsubscribe", "https://example.com/password/reset",
		"https://example.com/?auth=abcdef", "https://news.example/?access_token=secret", "https://news.example/?X-Amz-Signature=secret",
	}
	for _, dst := range unsafe {
		transport := feedTransport(func(req *http.Request) *http.Response {
			if req.URL.String() != "https://t.co/test" {
				t.Errorf("unsafe request to %s", req.URL)
			}
			return feedLocation(dst)
		})
		out := enrichFeed(context.Background(), transport, []string{dst, "https://t.co/test"}, []string{dst})
		if len(out.Articles) != 0 || len(out.Images) != 0 || out.Failed != 3 {
			t.Fatalf("unsafe target %q produced %+v", dst, out)
		}
	}
}

func TestEnrichFeedRejectsGatesAndOversizedData(t *testing.T) {
	const prose = "There is a long article here but the reader cannot access it anonymously."
	cases := map[string]string{
		"text/html":                `<script type="application/ld+json">{"isAccessibleForFree":false}</script><article>` + prose + "</article>",
		"text/html; charset=utf-8": `<article>` + prose + `</article><p>Log in to continue</p>`,
		"text/html; charset=UTF-8": `<title>News</title><meta property="og:description" content="` + prose + `"><script>` + prose + `</script>`,
		"text/plain":               strings.Repeat("x", (2<<20)+1),
		"application/octet-stream": prose,
	}
	for kind, body := range cases {
		transport := feedTransport(func(req *http.Request) *http.Response {
			return feedResponse(kind, body)
		})
		out := enrichFeed(context.Background(), transport, []string{"https://news.example/sensitive"}, nil)
		if out.Failed != 1 || len(out.Articles) != 0 {
			t.Fatalf("unexpected result for %q", kind)
		}
	}
}

func TestEnrichFeedLimitsAndCancellation(t *testing.T) {
	const origin = "https://news.example"
	var urls []string
	for i := 0; i < 10; i++ {
		urls = append(urls, fmt.Sprintf("%s/%d", origin, i))
	}
	images := make(map[string]string)
	for i, target := range urls[:8] {
		images[target] = feedPNG(t, 128+i, 128+i, uint8(i))
	}
	transport := feedTransport(func(req *http.Request) *http.Response {
		if strings.HasPrefix(req.Header.Get("Accept"), "image/") {
			return feedResponse("image/png", images[req.URL.String()])
		}
		return feedResponse("text/plain", strings.Repeat("語", 12000))
	})
	out := enrichFeed(context.Background(), transport, urls, urls)
	if out.Failed != 0 || len(out.Images) != 8 || len(out.Articles) != 3 {
		t.Fatalf("got %d failures, %d images, %d articles", out.Failed, len(out.Images), len(out.Articles))
	}
	for i, article := range out.Articles {
		if !utf8.ValidString(article) || utf8.RuneCountInString(article) != 10000 || !strings.Contains(article, urls[i]) {
			t.Fatal("wrong article order or clipping")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out = EnrichFeed(ctx, urls, urls)
	if out.Failed != 11 || len(out.Images)+len(out.Articles) != 0 {
		t.Error("ignored cancellation")
	}
}

func TestEnrichFeedCDNScope(t *testing.T) {
	const imageURL = "https://media.licdn.com/dms/image/v2/preview?e=1800000000&v=beta&t=abcde-fghij_0123456789"
	graph := feedPNG(t, 128, 64, 5)
	transport := feedTransport(func(req *http.Request) *http.Response {
		if req.URL.String() != imageURL || !strings.HasPrefix(req.Header.Get("Accept"), "image/") {
			t.Error("unexpected signed request")
		}
		return feedResponse("image/png", graph)
	})
	out := enrichFeed(context.Background(), transport, []string{imageURL}, []string{
		imageURL,
		imageURL + "&auth=1234",
		strings.Replace(imageURL, "media.licdn.com", "media.licdn.com.example", 1),
		strings.Replace(imageURL, "dms/image/", "redirect/", 1),
	})
	if len(out.Images) != 1 || out.Failed != 4 || len(out.Articles) != 0 || strings.Contains(out.Images[0], "licdn.com") {
		t.Fatal("CDN exception scope")
	}
}

func TestEnrichFeedPartialResults(t *testing.T) {
	const article = `<article>The product launched today with new search and filtering controls.
	<track kind="captions" src="https://photos.local/secret.vtt">
	<meta property="og:image" content="https://images.example/file?sig=secret"></article>`
	const origin = "https://news.example/"
	photo := feedPNG(t, 96, 96, 60)
	pixel := feedPNG(t, 1, 1, 0)
	transport := feedTransport(func(req *http.Request) *http.Response {
		switch req.URL.Path {
		case "/good":
			return feedResponse("text/html", article)
		case "/blocked":
			res := feedResponse("text/html", article)
			res.StatusCode = 403
			return res
		case "/empty":
			return feedResponse("text/html", "<article><h1>This headline has no corresponding article content.</h1></article>")
		case "/one", "/two":
			return feedResponse("image/png", photo)
		case "/pixel":
			return feedResponse("image/png", pixel)
		case "/invalid":
			return feedResponse("image/jpeg", "not an image")
		default:
			t.Errorf("unexpected request %q", req.URL)
			return feedResponse("text/plain", "")
		}
	})
	out := enrichFeed(context.Background(), transport, []string{origin + "good", origin + "blocked", origin + "empty"}, []string{origin + "one", origin + "two", origin + "pixel", origin + "invalid"})
	if out.Failed != 4 || len(out.Articles) != 1 || len(out.Images) != 1 || !strings.Contains(out.Articles[0], "new search") {
		t.Fatalf("got %d failures, %d images, %d articles", out.Failed, len(out.Images), len(out.Articles))
	}
}
