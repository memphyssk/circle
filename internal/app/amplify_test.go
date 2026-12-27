package app

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func amplifyRig(t *testing.T) (*approvalRig, amplifySource, amplifySource) {
	t.Helper()
	r, _ := newApprovalRig(t, false)
	r.mu.Lock()
	defer r.mu.Unlock()
	b := Board{Last: map[string]int64{"day": r.clock.UnixMilli()}}
	for i, name := range []string{"Maya Chen", "Ada Nguyen", "Sam Patel", "Riley Smith"} {
		suffix := strconv.Itoa(i)
		profile := "https://www.linkedin.com/in/example-" + suffix + "/"
		b.People = append(b.People, Person{ID: suffix, Profile: profile, Name: name, Note: "Northwind"})
		b.Items = append(b.Items, Observation{ID: suffix, Public: true, Kind: "post", URL: "https://www.linkedin.com/feed/update/urn:li:activity:1234567" + suffix + "/", Profile: profile, Author: name, Text: "What can we do about AI-generated code?", Date: r.clock.Add(-3 * time.Hour).Format(time.RFC3339)})
	}
	b.demoAmplify(r.clock)
	r.st.Demo = b
	var post, comment amplifySource
	for _, src := range r.st.Demo.amplifySources(r.clock) {
		if src.Kind == "comment" {
			comment = src
		}
		if src.Name == "Maya Chen" {
			post = src
		}
	}
	if post.ID == "" || comment.ID == "" {
		t.Fatal("missing demo evidence")
	}
	return r, post, comment
}
func TestAmplifyPublicAndConsent(t *testing.T) {
	skipLegacyContract(t)
	r, post, comment := amplifyRig(t)
	p := Params{Kind: "granted", Amplify: amplifyParams{Mode: "comment", Sources: []string{comment.ID}, How: "LinkedIn", Quote: comment.Text, Angle: "What if the person reviewing the change wrote a test first?"}}
	r.reject(t, "amplifyDraft", p)
	id, err := r.Handle("amplifyAsk", p)
	if err != nil {
		t.Fatal(err)
	}
	card := r.st.Demo.card(id.(string))
	if card.Kind != "message" || !strings.HasSuffix(card.Body, comment.URL) || card.Status != "review" {
		t.Fatal(card.Title)
	}
	r.do(t, "approve", Params{ID: card.ID, Rev: card.Rev})
	r.reject(t, "amplifyDraft", p)
	r.do(t, "amplifyConsent", p)
	original := p.Amplify.Quote
	p.Amplify.Quote = "An invented quotation from the author."
	r.reject(t, "amplifyDraft", p)
	p.Amplify.Quote = original
	id, err = r.Handle("amplifyDraft", p)
	if err != nil {
		t.Fatal(err)
	}
	card = r.st.Demo.card(id.(string))
	if card.Status != "review" || !strings.Contains(card.Body, comment.Name) || !strings.Contains(card.Body, original) || strings.Contains(card.Body, "https") || !strings.Contains(card.Comment, comment.URL) || len(card.Image) == 0 {
		t.Fatal(card.Body)
	}
	altered := *card
	altered.Body = strings.ReplaceAll(altered.Body, comment.Name, "Somebody")
	if altered.validate() == nil {
		t.Fatal("missing attribution")
	}
	altered = *card
	altered.Comment = "https://example.org"
	if altered.validate() == nil {
		t.Fatal("link substitution")
	}
	for i, o := range r.st.Demo.Items {
		if o.URL == post.URL {
			r.st.Demo.Items[i].Public = false
		}
	}
	r.reject(t, "approve", Params{ID: card.ID, Rev: card.Rev})
}
func TestAmplifyModes(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"spotlight", "product", "quote", "roundup", "people", "recommendation"} {
		t.Run(mode, func(t *testing.T) {
			r, post, _ := amplifyRig(t)
			p := Params{Kind: "granted", Amplify: amplifyParams{Mode: mode, Sources: []string{post.ID}, Quote: post.Text, Angle: "Which cases will our review catch before customers do?", How: "In person", Product: "AI-generated code"}}
			if mode == "roundup" || mode == "people" {
				r.reject(t, "amplifyDraft", p)
				for _, src := range r.st.Demo.amplifySources(r.clock) {
					if src.Kind == "post" && src.Profile != post.Profile {
						p.Amplify.Sources = append(p.Amplify.Sources, src.ID)
						break
					}
				}
			}
			if ampRequires(mode) {
				r.do(t, "amplifyConsent", p)
			}
			if mode == "recommendation" {
				r.reject(t, "amplifyRecommend", p)
				p.Amplify.Experience = "We worked together on a release migration."
				p.Amplify.Outcome = "I saw the team resolve a reproducible build failure."
				before := len(r.st.Demo.Cards)
				copy, e := r.Handle("amplifyRecommend", p)
				if e != nil || !strings.Contains(copy.(string), post.Name) || len(r.st.Demo.Cards) != before {
					t.Fatal(e, copy)
				}
				return
			}
			id, e := r.Handle("amplifyDraft", p)
			if e != nil {
				t.Fatal(e)
			}
			card := r.st.Demo.card(id.(string))
			if strings.Contains(card.Body, "Northwind") || strings.Contains(card.Target, "Northwind") || strings.Contains(card.Body, "maya@example.test") {
				t.Fatal("private context leaked")
			}
			if len(card.Amplify.Sources) != len(p.Amplify.Sources) {
				t.Fatal("source list changed")
			}
			r.do(t, "approve", Params{ID: card.ID, Rev: card.Rev})
			if len(r.st.Demo.Amplify.Used) == 0 {
				t.Fatal("missing cooldown")
			}
			r.reject(t, "amplifyDraft", p)
		})
	}
}
func TestAmplifyExpiryAndPrivacy(t *testing.T) {
	skipLegacyContract(t)
	r, post, _ := amplifyRig(t)
	p := Params{Amplify: amplifyParams{Mode: "spotlight", Sources: []string{post.ID}, Angle: "Contact me at hello@example.test"}}
	r.reject(t, "amplifyDraft", p)
	b := r.st.Demo
	for _, s := range b.amplifySources(r.clock.Add(32 * 24 * time.Hour)) {
		if s.ID == post.ID {
			t.Fatal("stale source")
		}
	}
	for i, c := range b.People {
		if c.Profile == post.Profile {
			b.People[i].Muted = true
		}
	}
	for _, s := range b.amplifySources(r.clock) {
		if s.ID == post.ID {
			t.Fatal("muted contact")
		}
	}
}
