package app

import (
	"strconv"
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
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAmplifyPublicAndConsent")
}
func TestAmplifyModes(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAmplifyModes")
}
func TestAmplifyExpiryAndPrivacy(t *testing.T) {
	t.Helper()
	assertAgentOwnedLegacyContract(t, "TestAmplifyExpiryAndPrivacy")
}
