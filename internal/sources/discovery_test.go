package sources

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDiscoverySeedsAreCanonicalPublicIdentities(t *testing.T) {
	const channel = "https://www.youtube.com/feeds/videos.xml?channel_id=" + channelExample
	const video = "https://www.youtube.com/watch?v=ZYX2x-w3_45"
	const stack = "https://insights.substack.com/feed"
	for _, tc := range [][3]string{
		{"https://InsigHts.substack.com/p/turns?token=drop#foot", "Substack", stack},
		{"https://insights.substack.com/", "Substack", stack},
		{"https://youtube.com/channel/" + channelExample + "/videos?si=discard", "YouTube", channel},
		{"https://www.youtube.com/@Video_Lab/featured?utm=abc", "YouTube", "https://www.youtube.com/@Video_Lab"},
		{"https://youtu.be/ZYX2x-w3_45?si=abc", "YouTube", video},
		{"https://m.youtube.com/shorts/ZYX2x-w3_45", "YouTube", video},
		{"https://www.youtube.com/watch?x=3&v=ZYX2x-w3_45#chapter", "YouTube", video},
	} {
		got, s := DiscoverySeed(tc[0])
		if got != tc[1] || s != tc[2] {
			t.Errorf("got %q %q for %q", got, s, tc[0])
		}
		if k, u := DiscoverySeed(s); k != got || u != s {
			t.Errorf("noncanonical seed: %s", s)
		}
	}
	for _, raw := range []string{
		"https://youtube.com.local/@name", "https://example.com/p/test", "https://www.substack.com/p/test", "https://a.b.substack.com/feed",
		"https://x@news.substack.com/p/slug", "http://test.substack.com", "https://private.substack.com:123",
		"https://private.substack.com/s/account", "https://news.substack.com.evil.example/feed", "https://youtu.be/short",
		"https://youtube.com/redirect?q=evil", "https://m.youtube.com:443/watch?v=ZYX2x-w3_45", "https://youtube.com/@divert.example@evil", "https://www.youtube.com/watch?v=ZYX2x-w3_4%2F",
	} {
		if k, s := DiscoverySeed(raw); k != "" || s != "" {
			t.Errorf("unexpected seed %q for %q", s, raw)
		}
	}
}

func TestDiscoveryResolveVideosAndRestrictReads(t *testing.T) {
	c := discoveryClient()
	const video = "https://www.youtube.com/watch?v=ZYX2x-w3_45"
	const feed = "https://www.youtube.com/feeds/videos.xml?channel_id=" + channelExample
	calls := 0
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		calls++
		if r.Method != "GET" || r.URL.String() != video || r.Header.Get("Authorization")+r.Header.Get("Cookie")+r.Header.Get("Referer") != "" {
			t.Fatal(r)
		}
		return feedResponse("text/html", `<link href="https://www.youtube.com/channel/UCabc" rel="canonical"><div><meta content="`+channelExample+`" itemprop="channelId"></div>`)
	})
	if got, err := resolveDiscovery(context.Background(), c, video); err != nil || got != feed {
		t.Fatal(got, err)
	}
	if got, err := resolveDiscovery(context.Background(), c, feed); err != nil || got != feed || calls != 1 {
		t.Fatal(got, err, calls)
	}
	if _, err := resolveDiscovery(context.Background(), c, video+"&track=private"); err == nil || calls != 1 {
		t.Fatal("noncanonical request")
	}
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		calls++
		return feedLocation("https://publisher.example.org/feed")
	})
	if _, err := resolveDiscovery(context.Background(), c, video); err == nil || calls != 2 {
		t.Fatal("redirect followed")
	}
	if _, _, err := fetch(context.Background(), c, "Substack", "https://demo.substack.com/feed", time.Now()); err == nil || calls != 3 {
		t.Fatal("automatic feed redirected to custom domain")
	}
	for _, raw := range []string{video, "https://www.youtube.com/@Demo", feed + "&junk=1", "https://publisher.example.org/feed", "https://demo.substack.com/p/an-article"} {
		kind := "YouTube"
		if !strings.Contains(raw, "youtube.com") {
			kind = "Substack"
		}
		if _, _, err := FetchDiscovered(context.Background(), kind, raw, time.Now()); err == nil {
			t.Errorf("accepted noncanonical subscription %s", raw)
		}
	}
}

func TestDiscoveryVideoMetadataIdentity(t *testing.T) {
	c := discoveryClient()
	const target = "https://www.youtube.com/watch?v=ZYX2x-w3_45"
	video := "incorrectId"
	c.Transport = feedTransport(func(r *http.Request) *http.Response {
		return feedResponse("text/html", `<script>var ytInitialPlayerResponse = {"videoDetails":{"videoId":"`+video+`","channelId":"`+channelExample+`"}};</script>`)
	})
	if _, e := resolveDiscovery(context.Background(), c, target); e == nil {
		t.Fatal("video mismatch")
	}
	video = "ZYX2x-w3_45"
	if got, e := resolveDiscovery(context.Background(), c, target); e != nil || !strings.HasSuffix(got, channelExample) {
		t.Fatal(got, e)
	}
}
