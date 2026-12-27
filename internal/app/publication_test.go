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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationDemoAndRevision")
}

func TestPublicationTransport(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationTransport")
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationStagingGuards")
}

func TestPublicationRejectsMalformedPackages(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationRejectsMalformedPackages")
}

func TestPublicationFinishRollback(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationFinishRollback")
}

func TestPublicationApprovalBindsEveryByte(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationApprovalBindsEveryByte")
}

func TestPublicationUnverifiedReceiptsStop(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationUnverifiedReceiptsStop")
}

func TestPublicationRejectsDetachedManifest(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationRejectsDetachedManifest")
}

func TestPublicationGuardOnDispatch(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationGuardOnDispatch")
}
func TestPublicationRequiresUpdatedBridge(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestPublicationRequiresUpdatedBridge")
}
