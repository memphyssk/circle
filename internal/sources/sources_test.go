package sources

import (
	"archive/zip"
	"bytes"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func sourceZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write([]byte(text)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestChatExports(t *testing.T) {
	c, e := Telegram([]byte(`{"name":"Ada","id":123,"messages":[{"id":4,"type":"message","date_unixtime":"1760000000","from":"Ada","from_id":"user2","text":["hello",{"type":"bold","text":" world"}]},{"type":"service"}]}`))
	if e != nil || c.ID != "123" || c.Skipped != 1 || len(c.Messages) != 1 || c.Messages[0].Text != "hello world" || c.Messages[0].At != 1760000000000 {
		t.Fatal(c, e)
	}
	m := c.Messages[0]
	m.Text = "updated"
	rows, n := Merge(c.Messages, []Message{m})
	if n != 1 || len(rows) != 1 || rows[0].Text != "updated" {
		t.Fatal(rows, n)
	}
	if _, e := Telegram([]byte(`{"chats":{"list":[]}}`)); e == nil {
		t.Fatal("account accepted")
	}
	data := "\u200e[31/10/25, 8:15:30\u202fPM] Ada: Hello\r\nsecond line\n[31/10/25, 8:16:30 PM] Me: <Media omitted>"
	c, e = WhatsAppFile("data.ZIP", sourceZip(t, map[string]string{"_chat.txt": data}), "dmy")
	if e != nil || len(c.Messages) != 1 || c.Messages[0].Text != "Hello\nsecond line" || time.UnixMilli(c.Messages[0].At).Hour() != 20 {
		t.Fatal(c, e)
	}
	us, e := WhatsApp([]byte("10/31/2025, 20:15:30 - Ada: Hello\nsecond line"), "mdy")
	if e != nil {
		t.Fatal(e)
	}
	if msgs, n := Merge(c.Messages, us.Messages); len(msgs) != 1 || n != 0 {
		t.Fatal(msgs, n)
	}
	if _, e := WhatsAppFile("two.zip", sourceZip(t, map[string]string{"a.txt": data, "b.txt": data}), "dmy"); e == nil {
		t.Fatal("ambiguous archive")
	}
}

func TestSourceDocuments(t *testing.T) {
	para := func(body string) string { return "<p><t>" + body + "</t></p>" }
	text, e := Document("proposal.docx", sourceZip(t, map[string]string{"word/document.xml": para("Ada &amp; Ben"), "word/comments.xml": para("unselected")}))
	if e != nil || text != "Ada & Ben" {
		t.Fatal(text, e)
	}
	text, e = Document("plan.pptx", sourceZip(t, map[string]string{"ppt/slides/slide11.xml": para("last"), "ppt/slides/slide2.xml": para("first")}))
	if e != nil || strings.Join(strings.Fields(text), " ") != "first last" {
		t.Fatal(text, e)
	}
	if _, e := Document("bad.md", []byte{0, 1}); e == nil {
		t.Fatal("binary accepted")
	}
}

func TestPublicSubscriptions(t *testing.T) {
	for _, addr := range []string{"::1", "::ffff:127.0.0.1", "192.168.1.1", "10.0.0.1", "169.254.169.254", "100.64.0.5", "192.0.2.1", "fd00::1", "2001:db8::1"} {
		if internet(netip.MustParseAddr(addr)) {
			t.Fatal(addr)
		}
	}
	for _, u := range []string{"http://feeds.example.com/feed", "https://localhost/feed", "https://127.0.0.1/feed", "https://printer.local", "https://user:pwd@example.com/feed", "https://example.com/feed?token=x", "https://example.com:8000/feed"} {
		if _, e := FeedURL("Podcast", u); e == nil {
			t.Fatal(u)
		}
	}
	id := "UC1234567890123456789012"
	target, e := FeedURL("YouTube", "https://www.youtube.com/channel/"+id+"/videos")
	if e != nil || !strings.HasSuffix(target, "?channel_id="+id) {
		t.Fatal(target, e)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rss := `<rss><channel><title>Show</title><item><title>Test</title><description><![CDATA[<b>Episode</b>]]></description><link>https://example.com/1</link><pubDate>Tue, 14 Oct 2025 15:01:00 +0000</pubDate></item><item><title>Duplicate</title><link>https://example.com/1</link><pubDate>Tue, 14 Oct 2025 15:01:00 +0000</pubDate></item></channel></rss>`
	title, rows, e := parseFeed(strings.NewReader(rss), "Podcast", now)
	if e != nil || title != "Show" || len(rows) != 1 || rows[0].Summary != "Episode" {
		t.Fatal(title, rows, e)
	}
	atom := `<feed xmlns:media="https://example.org"><title>Studio</title><entry><title>Intro</title><link rel="alternate" href="https://www.youtube.com/watch?v=someid"/><published>2025-10-22T00:10:15Z</published><media:group><media:description>Details</media:description></media:group></entry></feed>`
	title, rows, e = parseFeed(strings.NewReader(atom), "YouTube", now)
	if e != nil || title != "Studio" || len(rows) != 1 || rows[0].Summary != "Details" {
		t.Fatal(title, rows, e)
	}
}
