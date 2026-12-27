package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

// All provider traffic ends at the in-process approvalRig. The real command,
// staging, persistence and dispatch paths still run in the personal workspace.
func publicationRig(t *testing.T, live bool, network, format string, source bool) (*approvalRig, Params, Params) {
	t.Helper()
	var r *approvalRig
	if live {
		r = newXReaderFixture(t)
		r.Hello.Version = bridge.TabVersion
	} else {
		r, _ = newApprovalRig(t, false)
	}
	p := Params{Live: live, Network: network, Kind: format, Format: formatParams{Topic: "AI code review"}}
	b := r.st.board()
	b.Last["day"] = r.clock.UnixMilli()
	if source {
		b.News = []editor.Story{{Source: "Fixture", Title: "Code review changes", URL: "https://example.org/one", Published: r.clock}}
		p.ID = b.formatState(r.clock).Sources[0].ID
	}
	result, err := r.Handle("formatMake", p)
	if err != nil {
		t.Fatal(err)
	}
	f := Params{Live: live, ID: result.(string), Rev: 1}
	r.do(t, "formatQueue", f)
	it := b.formatItem(f.ID)
	c := b.card(it.CardID)
	if !c.Manual || c.Status != "review" || c.Publish != nil || c.FormatID != it.ID || it.Bound != formatSeal(*c) {
		t.Fatal("native draft did not enter preparation")
	}
	if live {
		r.st.Settings.AIKey = "fixture-key"
		for _, net := range []string{"x", "linkedin"} {
			run := r.st.Real.profileRun(net)
			run.Account = r.st.Settings.ownerID(net).profile
			run.Installation = fixtureInstall
			run.Attempt, run.Scanned = r.clock.UnixMilli(), r.clock.UnixMilli()
			run.AttemptVersion = bridge.TabVersion
		}
	}
	return r, f, Params{Live: live, ID: c.ID, Rev: c.Rev}
}

// Report status failures without dumping full images or video frames.
func publicationState(t *testing.T, r *approvalRig, status string, frames int) Card {
	t.Helper()
	r.Tick()
	b := r.settled(t, frames)
	if len(b.Cards) != 1 {
		t.Fatalf("got %d cards, expected one", len(b.Cards))
	}
	c := b.Cards[0]
	if c.Status != status {
		t.Fatalf("status %s, expected %s (%s)", c.Status, status, c.Result)
	}
	return c
}

func publicationStart(t *testing.T, r *approvalRig, p Params) Params {
	t.Helper()
	token, err := r.Handle("mediaStart", p)
	if err != nil {
		t.Fatal(err)
	}
	p.OtherID = token.(string)
	if p.OtherID == "" {
		t.Fatal("empty upload token")
	}
	return p
}

func publicationAsset(name string, data []byte) PublicationAsset {
	return PublicationAsset{Name: name, Alt: "An illustration for the review.", Size: len(data), Data: data, Hash: digest(data)}
}

// These are container-signature fixtures. Playback and rendering belong to
// the browser tests. The large PDF exercises different WebKit and Chrome
// chunk boundaries and the gallery exercises per-file slicing and ordering.
func publicationFixture(t *testing.T, kind string, slides int) *Publication {
	t.Helper()
	v := &Publication{FormatRev: 1, Kind: kind, Title: "The handover test"}
	switch kind {
	case "poll":
		// Client-supplied choices must be ignored in favor of the saved draft.
		v.Question = "Unexpected substitute?"
		v.Options = []string{"Not the first", "Not the second"}
	case "gallery":
		img := image.NewGray(image.Rect(0, 0, 1024, 1024))
		for i := 0; i < slides; i++ {
			img.Pix[i] = byte(i + 1)
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			v.Assets = append(v.Assets, publicationAsset(fmt.Sprintf("slide-%d.png", i+1), buf.Bytes()))
		}
	case "document":
		pdf := []byte("%PDF-1.7\n%" + strings.Repeat("x", 820<<10) + "\n%%EOF\n")
		v.Assets = []PublicationAsset{publicationAsset("slides.pdf", pdf)}
	case "video":
		v.Assets = []PublicationAsset{publicationAsset("demo.mp4", []byte("\x00\x00\x00\x10ftypisom0000moov0000mdat"))}
	default:
		t.Fatal("unexpected test format")
	}
	return v
}

func publicationUpload(t *testing.T, r *approvalRig, p Params, v *Publication) Params {
	t.Helper()
	p = publicationStart(t, r, p)
	p.Publish = v.summary()
	for i, asset := range v.Assets {
		// Hash values are computed by the Mac from staged bytes.
		p.Publish.Assets[i].Hash = "untrusted client hash"
		for data := asset.Data; len(data) > 0; {
			n := min(512<<10, len(data))
			chunk := p
			chunk.Publish = nil
			chunk.Data = base64.StdEncoding.EncodeToString(data[:n])
			result, err := r.Handle("mediaChunk", chunk)
			p.At += int64(n)
			if err != nil || result != int(p.At) {
				t.Fatalf("upload offset %d, ack %v, err %v", p.At, result, err)
			}
			data = data[n:]
		}
	}
	return p
}

func publicationReady(t *testing.T, r *approvalRig, p Params, v *Publication) Params {
	t.Helper()
	finish := publicationUpload(t, r, p, v)
	r.do(t, "mediaFinish", finish)
	r.reject(t, "mediaFinish", finish)
	r.reject(t, "approve", p)
	p.Rev++
	c := publicationState(t, r, "review", 0)
	if c.Rev != p.Rev || c.Manual || c.Publish == nil || c.Publish.Kind != v.Kind || c.Publish.FormatRev != 1 || c.ApprovedHash != "" || c.validate() != nil {
		t.Fatal("package failed to enter a new review revision")
	}
	if err := r.st.board().guardPackage(c, r.clock); err != nil {
		t.Fatal(err)
	}
	if v.Kind == "poll" {
		it := r.st.board().formatItem(c.FormatID)
		if c.Publish.Question != it.Draft.Question || !slices.Equal(c.Publish.Options, it.Draft.Options) || c.Publish.Title != "" || c.Publish.Question == v.Question {
			t.Fatal("poll did not use saved choices")
		}
	} else {
		visible := r.view()["Cards"].([]Card)[0].Publish
		for i, want := range v.Assets {
			got := c.Publish.Assets[i]
			if got.Hash != digest(want.Data) || got.Name != want.Name || !bytes.Equal(got.Data, want.Data) || visible.Assets[i].Data != nil || visible.Assets[i].Hash != got.Hash {
				t.Fatalf("asset %d failed storage or redaction", i)
			}
			read := p
			read.Posts = i
			data, err := r.Handle("mediaRead", read)
			if err != nil || data != base64.StdEncoding.EncodeToString(want.Data) {
				t.Fatalf("bad preview %d", i)
			}
			read.Rev--
			r.reject(t, "mediaRead", read)
		}
	}
	read := p
	read.Posts = len(v.Assets)
	r.reject(t, "mediaRead", read)
	read.Posts = -1
	r.reject(t, "mediaRead", read)
	return p
}

func TestPublicationDemoAndRevision(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, false, "", "poll", false)
	r.reject(t, "approve", p)
	r.reject(t, "batch", Params{Selected: []cardKey{{ID: p.ID, Rev: p.Rev}}})
	p = publicationReady(t, r, p, publicationFixture(t, "poll", 0))
	for _, method := range []string{"mediaStart", "newArt", "alternatives", "manual", "edit", "thread", "adapt"} {
		r.reject(t, method, p)
	}
	f.Allow = true
	r.reject(t, "formatDone", f)
	f.Format.Draft = r.st.Demo.formatItem(f.ID).Draft
	f.Format.Draft.Question = "What should we measure before expanding the pilot?"
	r.do(t, "formatSave", f)
	r.reject(t, "approve", p)
	c := publicationState(t, r, "review", 0)
	if c.Publish != nil || !c.Manual || c.Rev != p.Rev+1 {
		t.Fatal("editing retained a prepared package")
	}
	p.Rev = c.Rev
	r.reject(t, "approve", p)
	old := publicationUpload(t, r, p, publicationFixture(t, "poll", 0))
	r.reject(t, "mediaFinish", old)
	next := publicationStart(t, r, p)
	next.Publish = &Publication{Kind: "poll", FormatRev: 2}
	r.do(t, "mediaFinish", next)
	p.Rev++
	r.do(t, "approve", p)
	c = publicationState(t, r, "simulated", 0)
	if c.Publish.Question != f.Format.Draft.Question || c.Permalink != "" || c.ApprovedHash != "" {
		t.Fatal("demo simulated an external receipt or used old content")
	}
}

func TestPublicationTransport(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		network, format, kind string
		source                bool
	}{
		{"", "poll", "poll", true}, {"x", "poll", "poll", false},
		{"", "carousel", "document", false}, {"x", "carousel", "gallery", true},
		{"", "video", "video", false}, {"x", "video", "video", false},
	} {
		t.Run(strategyNetwork(tc.network)+"/"+tc.kind, func(t *testing.T) {
			r, f, p := publicationRig(t, true, tc.network, tc.format, tc.source)
			r.reject(t, "approve", p)
			it := r.st.Real.formatItem(f.ID)
			expected := publicationFixture(t, tc.kind, len(it.Draft.Slides))
			p = publicationReady(t, r, p, expected)
			if tc.network == "" {
				r.transform = func(cmd Object, out *Reply) {
					out.Account = fixtureAccount
					out.URL = fixturePost
					if cmd["kind"] == "comment" {
						out.Receipt = postedReply
					}
				}
			}
			var raw []byte
			for _, asset := range expected.Assets {
				raw = append(raw, asset.Data...)
			}
			chunks := (len(raw) + (384 << 10) - 1) / (384 << 10)
			frames := chunks + 1
			if tc.source {
				frames++
			}
			r.do(t, "approve", p)
			done := publicationState(t, r, "confirmed", frames)
			post := r.frames[chunks].Object
			ref, audience := fixturePost, "public"
			if tc.network == "x" {
				ref, audience = xReaderPublished, "default"
			}
			if done.Permalink != ref || done.ApprovedHash != done.hash() || post["type"] != "execute" || post["body"] != done.Body || post["approved"] != done.Approved || post["audience"] != audience || post["imageSHA256"] != digest(raw) {
				t.Fatal("wrong receipt, audience, approved copy or packed hash")
			}
			manifest := post["publish"].(*Publication)
			if manifest.Kind != tc.kind || len(manifest.Assets) != len(expected.Assets) {
				t.Fatal("manifest shape")
			}
			for i, asset := range manifest.Assets {
				if asset.Data != nil || asset.Hash != expected.Assets[i].Hash || asset.Size != expected.Assets[i].Size {
					t.Fatal("client bytes or hashes leaked into manifest")
				}
			}
			var packed []byte
			media := []string{}
			for i, frame := range r.frames {
				if frame.persisted.ApprovedHash != done.ApprovedHash || frame.persisted.hash() != done.ApprovedHash || frame.Object["installation"] != fixtureInstall || frame.Object["account"] != done.Account {
					t.Fatalf("unbound frame %d", i)
				}
				if i > chunks {
					break
				}
				if frame.persisted.Status != "sending" {
					t.Fatal("missing durable send intent")
				}
				if i == chunks {
					break
				}
				v := frame.Object
				if v["type"] != "attachment" || v["id"] != post["id"] || v["index"] != i || v["count"] != chunks || v["deadline"] != post["deadline"] {
					t.Fatalf("misordered frame %d", i)
				}
				part := v["chunk"].(string)
				data, err := base64.StdEncoding.Strict().DecodeString(part)
				if err != nil || len(part) > 524288 {
					t.Fatal("worker frame encoding or limit")
				}
				media = append(media, part)
				packed = append(packed, data...)
			}
			if !bytes.Equal(raw, packed) {
				t.Fatal("outgoing bytes differed from prepared assets")
			}
			if tc.source {
				follow := r.frames[frames-1]
				if follow.persisted.Status != "linking" || follow.persisted.Permalink != ref || follow.Object["publish"] != nil || follow.Object["kind"] != "comment" || follow.Object["url"] != ref || follow.Object["body"] != done.Comment || follow.Object["targetText"] != done.Body {
					t.Fatal("source reply detached from verified parent")
				}
			}
			r.reject(t, "mediaStart", p)
			r.reject(t, "approve", p)
			publicationState(t, r, "confirmed", frames)
			t.Run("extensionProtocol", func(t *testing.T) { publicationProtocol(t, post, media) })
		})
	}
}

// Exercise the actual worker schema and isolated-world hash verifier with
// Go's JSON encoding. No browser or provider is involved.
func publicationProtocol(t *testing.T, post Object, chunks []string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable for the optional extension contract check")
	}
	payload, err := json.Marshal(Object{"cmd": post, "chunks": chunks})
	if err != nil {
		t.Fatal(err)
	}
	const check = `
 if(Number(process.versions.node.split(".")[0])<18 || !require("buffer").File)process.exit(77);
 const assert=require("node:assert/strict");
 const {cmd,chunks}=JSON.parse(require("node:fs").readFileSync(0,"utf8"));
 globalThis.crypto ??= require("node:crypto").webcrypto;
 globalThis.File ??= require("node:buffer").File;
 require("./../../Extension/protocol.js");
 Date.now=()=>cmd.approved;
 const api=cmd.account.startsWith("https://x.com/")?CircleX:CircleBridge;
 assert(api.validate(cmd,cmd.installation));
 assert(!api.validate(cmd,cmd.installation,cmd.deadline));
 (async()=>{
   const files=await CircleFiles.decode(cmd,chunks);
   assert.deepEqual(files.map(x=>[x.name,x.size]),(cmd.publish.Assets||[]).map(x=>[x.Name,x.Size]));
   if(!files.length){
     await assert.rejects(CircleFiles.decode(cmd,["YWJj"]));
     return;
   }
   const changed=structuredClone(cmd);
   changed.publish.Assets[0].Hash="0".repeat(64);
   await assert.rejects(CircleFiles.decode(changed,chunks));
   await assert.rejects(CircleFiles.decode({...cmd,imageSHA256:"0".repeat(64)},chunks));
   await assert.rejects(CircleFiles.decode(cmd,chunks.slice(1)));
 })().catch(e=>{console.error(e);process.exitCode=1});
 `
	run := exec.Command(node, "-e", check)
	run.Stdin = bytes.NewReader(payload)
	if msg, err := run.CombinedOutput(); err != nil {
		if run.ProcessState != nil && run.ProcessState.ExitCode() == 77 {
			t.Skip("Node lacks the File API needed by the optional extension check")
		}
		t.Fatalf("extension rejected packet: %v %s", err, msg)
	}
}

func TestPublicationStagingGuards(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "", "video", false)
	v := publicationFixture(t, "video", 0)
	chunk := base64.StdEncoding.EncodeToString(v.Assets[0].Data)
	prev := publicationStart(t, r, p)
	fresh := publicationStart(t, r, p)
	prev.Data = chunk
	r.reject(t, "mediaChunk", prev)
	r.do(t, "mediaCancel", prev)
	fresh.Data = chunk
	r.do(t, "mediaChunk", fresh)
	r.reject(t, "mediaChunk", fresh)
	if r.mediaStage != nil {
		t.Fatal("out of sequence upload still active")
	}
	for _, data := range []string{"", "bad base64!", base64.StdEncoding.EncodeToString(make([]byte, (512<<10)+1))} {
		q := publicationStart(t, r, p)
		q.Data = data
		r.reject(t, "mediaChunk", q)
		if r.mediaStage != nil {
			t.Fatal("bad chunk retained")
		}
	}
	q := publicationUpload(t, r, p, v)
	r.do(t, "mediaCancel", q)
	r.reject(t, "mediaFinish", q)
	q = publicationUpload(t, r, p, v)
	r.clock = r.clock.Add(3 * time.Minute)
	r.reject(t, "mediaFinish", q)
	q = publicationUpload(t, r, p, v)
	f.Format.Draft = r.st.Real.formatItem(f.ID).Draft
	f.Format.Draft.Body = "How would you test this with a real customer?"
	r.do(t, "formatSave", f)
	r.reject(t, "mediaFinish", q)
	q.Rev++
	r.reject(t, "mediaFinish", q)
	current := publicationState(t, r, "review", 0)
	if current.Publish != nil || !current.Manual || current.Rev != p.Rev+1 {
		t.Fatal("stale transfer replaced a revised draft")
	}
}

func TestPublicationRejectsMalformedPackages(t *testing.T) {
	skipLegacyContract(t)
	cases := []struct {
		name, kind string
		edit       func(*Card)
	}{
		{"unsupported format", "poll", func(c *Card) { c.Publish.Kind = "other" }},
		{"unbound", "video", func(c *Card) { c.FormatID = "" }},
		{"manual", "video", func(c *Card) { c.Manual = true }},
		{"thread", "poll", func(c *Card) { c.Thread = []string{"Another post."} }},
		{"mention", "video", func(c *Card) { c.MentionName = "Maya" }},
		{"document on X", "document", func(c *Card) { c.Network = "x" }},
		{"gallery on LinkedIn", "gallery", func(c *Card) { c.Network = "" }},
		{"wrong checksum", "video", func(c *Card) { c.Publish.Assets[0].Hash = digest([]byte("different bytes")) }},
		{"wrong declared size", "video", func(c *Card) { c.Publish.Assets[0].Size++ }},
		{"bad name", "video", func(c *Card) { c.Publish.Assets[0].Name = "../wrong.mp4" }},
		{"missing alt", "video", func(c *Card) { c.Publish.Assets[0].Alt = " " }},
		{"bad mp4 signature", "video", func(c *Card) { c.Publish.Assets[0] = publicationAsset("example.mp4", []byte("0000ftypisommoov")) }},
		{"incomplete document", "document", func(c *Card) {
			c.Publish.Assets[0] = publicationAsset("slides.pdf", []byte("%PDF-1.4\nMissing trailer"))
		}},
		{"non-square gallery entry", "gallery", func(c *Card) { c.Publish.Assets[0] = publicationAsset("wrong.png", approvalPost().Image) }},
		{"too few images", "gallery", func(c *Card) { c.Publish.Assets = c.Publish.Assets[:1] }},
		{"poll with attachments", "poll", func(c *Card) {
			c.Publish.Assets = []PublicationAsset{publicationAsset("body.png", approvalPost().Image)}
		}},
		{"duplicate choices", "poll", func(c *Card) { c.Publish.Options = []string{"Choose me", "CHOOSE ME"} }},
		{"too long", "poll", func(c *Card) { c.Publish.Options[0] = strings.Repeat("x", 26) }},
		{"carriage return", "poll", func(c *Card) { c.Publish.Question = "Why\ris this?" }},
		{"question missing on X", "poll", func(c *Card) { c.Network = "x" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := approvalPost()
			c.FormatID = "fixture"
			c.Publish = publicationFixture(t, tc.kind, 2)
			if tc.kind == "gallery" {
				c.Network = "x"
			}
			if err := c.checkPublication(); err != nil {
				t.Fatal("invalid fixture", err)
			}
			tc.edit(&c)
			if c.checkPublication() == nil {
				t.Fatal("invalid native package accepted")
			}
		})
	}
}

func TestPublicationFinishRollback(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "x", "video", false)
	v := publicationFixture(t, "video", 0)
	for _, tc := range []struct {
		name   string
		change func(*Publication)
	}{
		{"stale format revision", func(m *Publication) { m.FormatRev++ }},
		{"wrong media type", func(m *Publication) { m.Kind = "gallery" }},
		{"size below zero", func(m *Publication) { m.Assets[0].Size = -1 }},
		{"unstaged bytes", func(m *Publication) { m.Assets[0].Size++ }},
		{"trailing data", func(m *Publication) { m.Assets[0].Size-- }},
		{"invalid filename", func(m *Publication) { m.Assets[0].Name = "ignored.exe" }},
		{"storage unavailable", func(m *Publication) { r.store.fail = "review" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := publicationUpload(t, r, p, v)
			tc.change(q.Publish)
			r.reject(t, "mediaFinish", q)
			r.store.fail = ""
			if r.mediaStage != nil {
				t.Fatal("finish token survived failure")
			}
			r.reject(t, "mediaFinish", q)
			disk := r.settled(t, 0)
			for _, b := range []*Board{&disk, &r.st.Real} {
				c := b.card(p.ID)
				if c.Rev != p.Rev || c.Publish != nil || !c.Manual || c.Status != "review" || !b.formatItem(f.ID).Manual || b.guardPackage(*c, r.clock) == nil {
					t.Fatal("provider package became approvable after failed finish")
				}
			}
		})
	}
	if r.store.failures != 1 {
		t.Fatal("missing failure injection")
	}
	publicationReady(t, r, p, v)
}

func TestPublicationApprovalBindsEveryByte(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "", "video", false)
	p = publicationReady(t, r, p, publicationFixture(t, "video", 0))
	b := &r.st.Real
	c := b.card(p.ID)
	old := *c
	old.Body += " Changed."
	if b.guardPackage(old, r.clock) == nil || b.guardPackage(*c, r.clock.AddDate(0, 0, 1)) == nil {
		t.Fatal("guard accepted a detached version or a stale day")
	}
	it := b.formatItem(f.ID)
	it.Rev++
	if b.guardPackage(*c, r.clock) == nil {
		t.Fatal("stale format accepted")
	}
	it.Rev--
	r.mu.Lock()
	r.busy["read"] = true
	r.mu.Unlock()
	r.do(t, "approve", p)
	r.mu.Lock()
	c = b.card(p.ID)
	asset := &c.Publish.Assets[0]
	asset.Data[len(asset.Data)-1] = 'X'
	// Recompute a valid file digest. The entire approved card is also sealed.
	asset.Hash = digest(asset.Data)
	invalidated := c.hash() != c.ApprovedHash
	delete(r.busy, "read")
	r.mu.Unlock()
	if !invalidated {
		t.Fatal("approval did not bind the outgoing bytes")
	}
	revoked := publicationState(t, r, "review", 0)
	if revoked.ApprovedHash != "" || revoked.Rev != p.Rev+1 {
		t.Fatal("tampered send did not return to review")
	}
}

func TestPublicationUnverifiedReceiptsStop(t *testing.T) {
	skipLegacyContract(t)
	for _, tc := range []struct {
		name, network, status string
		frames                int
		adjust                func(Object, *Reply)
	}{
		{"missing LinkedIn permalink", "", "unknown", 1, func(_ Object, res *Reply) { res.Account = fixtureAccount; res.URL = "" }},
		{"wrong X author", "x", "unknown", 1, func(_ Object, res *Reply) { res.URL = xReaderPost }},
		{"source reply missing", "x", "unknown", 2, func(v Object, res *Reply) {
			if v["kind"] == "comment" {
				res.Receipt = ""
			}
		}},
		{"declined source reply", "x", "partial", 2, func(v Object, res *Reply) {
			if v["kind"] == "comment" {
				res.Status = "error"
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _, p := publicationRig(t, true, tc.network, "poll", true)
			p = publicationReady(t, r, p, publicationFixture(t, "poll", 0))
			normal := r.transform
			r.transform = func(v Object, res *Reply) { normal(v, res); tc.adjust(v, res) }
			r.do(t, "approve", p)
			c := publicationState(t, r, tc.status, tc.frames)
			if tc.frames == 2 && c.Permalink != xReaderPublished || tc.frames == 1 && c.Permalink != "" {
				t.Fatal("verified parent lost or unknown parent fabricated")
			}
			r.reject(t, "approve", p)
			publicationState(t, r, tc.status, tc.frames)
		})
	}
}

func TestPublicationRejectsDetachedManifest(t *testing.T) {
	skipLegacyContract(t)
	// Each replacement passes the container validator independently. Approval
	// must also compare it with the exact saved format and its content.
	for _, tc := range []struct {
		name, network, format, kind string
		replace                     func(*Publication)
	}{
		{"poll text", "", "poll", "poll", func(p *Publication) { p.Question = "A different question?" }},
		{"poll choice order", "x", "poll", "poll", func(p *Publication) { slices.Reverse(p.Options) }},
		{"document instead of video", "", "video", "video", func(p *Publication) {
			p.Kind = "document"
			p.Assets = []PublicationAsset{publicationAsset("doc.pdf", []byte("%PDF-1.7\n%%EOF\n"))}
		}},
		{"missing gallery slide", "x", "carousel", "gallery", func(p *Publication) { p.Assets = p.Assets[:len(p.Assets)-1] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, f, p := publicationRig(t, true, tc.network, tc.format, false)
			slides := len(r.st.Real.formatItem(f.ID).Draft.Slides)
			p = publicationReady(t, r, p, publicationFixture(t, tc.kind, slides))
			c := r.st.Real.card(p.ID)
			tc.replace(c.Publish)
			if err := c.validate(); err != nil {
				t.Fatal("replacement must be valid on its own", err)
			}
			if r.st.Real.guardPackage(*c, r.clock) == nil {
				t.Fatal("format guard accepted a different manifest")
			}
			r.reject(t, "approve", p)
			r.reject(t, "batch", Params{Live: true, Selected: []cardKey{{ID: p.ID, Rev: p.Rev}}})
			publicationState(t, r, "review", 0)
		})
	}
}

func TestPublicationGuardOnDispatch(t *testing.T) {
	skipLegacyContract(t)
	r, f, p := publicationRig(t, true, "x", "poll", false)
	p = publicationReady(t, r, p, publicationFixture(t, "poll", 0))
	r.mu.Lock()
	r.busy["read"] = true
	r.mu.Unlock()
	r.do(t, "approve", p)
	r.mu.Lock()
	// Simulate an inconsistent restored draft. The approved card's hash is
	// still intact, so only the format guard can stop this dispatch.
	it := r.st.Real.formatItem(f.ID)
	it.Draft.Options[0] = "Changed option"
	delete(r.busy, "read")
	r.mu.Unlock()
	r.Tick()
	r.settled(t, 0)
}
func TestPublicationRequiresUpdatedBridge(t *testing.T) {
	skipLegacyContract(t)
	r, _, p := publicationRig(t, true, "x", "poll", false)
	p = publicationReady(t, r, p, publicationFixture(t, "poll", 0))
	for _, version := range []string{"", "0.8.0"} {
		r.Hello.Version = version
		r.reject(t, "approve", p)
		publicationState(t, r, "review", 0)
	}
}
