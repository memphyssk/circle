package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Exercise both real dispatch routes with a synthetic Chrome sender. As with
// the native packet tests, the fixture never opens a browser or contacts a
// provider. Every case includes a separate, verified author source reply.
func TestFormatImageTransport(t *testing.T) {
	skipLegacyContract(t)
	png := publicationFixture(t, "gallery", 1).Assets[0].Data
	for _, network := range []string{"", "x"} {
		for _, spec := range editor.Formats {
			if spec.Native {
				continue
			}
			t.Run(strategyNetwork(network)+"/"+spec.ID, func(t *testing.T) {
				r := newXReaderFixture(t)
				b := &r.st.Real
				b.Last["day"] = r.clock.UnixMilli()
				account, ref, audience := xReaderSelf, xReaderPublished, "default"
				if network == "" {
					account, ref, audience = fixtureAccount, fixturePost, "public"
					r.transform = func(_ Object, res *Reply) { res.Account = fixtureAccount; res.URL = fixturePost }
				}
				b.News = []editor.Story{
					{Title: "Checking a release", Source: "Fixture", URL: "https://example.org/check", Published: r.clock},
					{Title: "Measuring review time", Source: "Fixture", URL: "https://example.org/review", Published: r.clock.Add(-time.Hour)},
				}
				// Four authors in two distinct public conversations provide the chart.
				if spec.ID == "chart" {
					for i := 0; i < 4; i++ {
						b.Items = append(b.Items, Observation{ID: fmt.Sprint(i), Kind: "post", Public: true, Author: fmt.Sprintf("Writer %d", i),
							Profile: fmt.Sprintf("https://www.linkedin.com/in/fixture-author-%d/", i), URL: fmt.Sprintf("https://www.linkedin.com/feed/update/urn:li:activity:6666666%d/", i),
							Date: r.clock.Add(-2 * time.Hour).Format(time.RFC3339), Text: []string{"We are improving code review for Orbit 2.", "We are testing accessibility for WCAG 2.2."}[i%2]})
					}
				}
				input := Params{Live: true, Kind: spec.ID, Network: network, ID: "news-" + digest([]byte(b.News[0].URL)), Format: formatParams{Topic: "AI code review"}}
				if spec.Consent {
					input.Format.PartnerID = b.person("Casey Lin", "", "https://www.linkedin.com/in/fixture-casey/").ID
					input.Format.Contribution = "I check the smallest change first — even on a Friday."
				}
				result, err := r.Handle("formatMake", input)
				if err != nil {
					t.Fatal(err)
				}
				queue := Params{Live: true, ID: result.(string), Rev: 1}
				if spec.Consent {
					r.reject(t, "formatQueue", queue)
					queue.Allow = true
					r.do(t, "formatConsent", queue)
					queue.Rev++
				}
				custom := spec.ID == "meme" || spec.ID == "chart"
				if custom {
					r.reject(t, "formatQueue", queue)
					queue.Data = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
				}
				r.do(t, "formatQueue", queue)
				preview := publicationState(t, r, "review", 0)
				sources := b.News[0].URL
				if spec.ID == "roundup" && network == "" {
					sources += "\n" + b.News[1].URL
				}
				if preview.Publish != nil || preview.Manual || preview.FormatID != queue.ID || preview.Network != network || preview.Account != account || preview.Comment != sources || strings.Contains(preview.Body, "https://") || len(preview.Image) == 0 || preview.Alt == "" {
					t.Fatal("preview lost its format, destination, media or source placement")
				}
				if custom && !bytes.Equal(preview.Image, png) {
					t.Fatal("replaced the reviewed PNG")
				}
				if spec.Consent && !strings.Contains(preview.Body, "Casey Lin -- "+input.Format.Contribution) {
					t.Fatal("contributor text changed")
				}
				if spec.ID == "chart" && len(b.formatItem(queue.ID).Chart) < 2 {
					t.Fatal("missing chart evidence")
				}
				approve := Params{Live: true, ID: preview.ID, Rev: preview.Rev}
				r.do(t, "approve", approve)
				chunks := (len(preview.Image) + (384 << 10) - 1) / (384 << 10)
				done := publicationState(t, r, "confirmed", chunks+2)
				post, reply := r.frames[chunks], r.frames[chunks+1]
				if done.ApprovedHash != done.hash() || done.Permalink != ref || post.persisted.Status != "sending" || post.Object["kind"] != "post" || post.Object["audience"] != audience || post.Object["body"] != preview.Body || post.Object["imageSHA256"] != digest(preview.Image) || post.Object["altText"] != preview.Alt || post.Object["publish"] != nil {
					t.Fatal("transport differs from approved image post")
				}
				var raw []byte
				for i, frame := range r.frames {
					cmd := frame.Object
					if frame.persisted.hash() != done.ApprovedHash || frame.persisted.ApprovedHash != done.ApprovedHash || cmd["installation"] != fixtureInstall || cmd["account"] != account {
						t.Fatalf("frame %d not bound to stored intent", i)
					}
					if i >= chunks {
						continue
					}
					if cmd["type"] != "attachment" || cmd["id"] != post.Object["id"] || cmd["index"] != i || cmd["count"] != chunks {
						t.Fatalf("incorrect image chunk %d", i)
					}
					data, err := base64.StdEncoding.Strict().DecodeString(cmd["chunk"].(string))
					if err != nil {
						t.Fatal(err)
					}
					raw = append(raw, data...)
				}
				if !bytes.Equal(raw, preview.Image) {
					t.Fatal("outgoing image was modified")
				}
				if reply.persisted.Status != "linking" || reply.persisted.Permalink != ref || reply.Object["kind"] != "comment" || reply.Object["url"] != ref || reply.Object["targetText"] != preview.Body || reply.Object["body"] != sources || reply.Object["id"] == post.Object["id"] {
					t.Fatal("source comment missing or attached to another post")
				}
				r.reject(t, "approve", approve)
				publicationState(t, r, "confirmed", chunks+2)
			})
		}
	}
}
