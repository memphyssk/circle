package app

import (
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func campaignSetup(t *testing.T) (*approvalRig, campaignInput, editor.Campaign) {
	t.Helper()
	r, _ := ideaSetup(t)
	b := &r.st.Real
	b.Mission.begin()
	b.Mission.Tracks["business"] = missionTrack{Priority: 20}
	b.News = []editor.Story{{Title: "Flat pricing for bursty workloads", URL: "https://example.org/cloud", Source: "Hacker News", Published: r.clock.Add(-time.Hour)}}
	in := b.campaignInput(r.st.Settings, r.clock)
	if len(in.brief.Signals) != 2 || in.brief.Objective != "business" || in.brief.Network != "LinkedIn" || in.brief.Signals[0].Context != "A connection" {
		t.Fatalf("bad public evidence %+v", in.brief)
	}
	d := editor.Campaign{Primary: 0, Secondary: 1, Title: "A cloud bill swap", Why: "Both sources point to the same billing dilemma.", Body: "When would a higher but predictable cloud bill be worth it? Share one example.", Caption: "The invoice has entered the chat.", FollowUp: "If two teams respond, compare the tradeoffs.", Measure: "Two examples in a week."}
	return r, in, d
}

func TestCampaignApprovalAndEvidence(t *testing.T) {
	skipLegacyContract(t)
	r, in, d := campaignSetup(t)
	b := &r.st.Real
	b.mergeCampaigns(in, []editor.Campaign{d, d}, r.st.Settings, r.clock)
	v := r.view()["Hub"].(hubState)
	if len(b.Hub.Campaigns) != 1 || len(b.Cards) != 0 {
		t.Fatal("premature execution or duplicate proposals")
	}
	p := Params{Live: true, ID: b.Hub.Campaigns[0].ID}
	found := false
	for _, m := range v.Items {
		if m.ID == p.ID {
			found = m.Area == "campaigns" && m.Campaign.Body == d.Body && m.Campaign.Sources[0].URL == xReaderPost
		}
	}
	if !found {
		t.Fatal("missing campaign preview")
	}
	r.do(t, "hubCampaign", p)
	r.reject(t, "hubCampaign", p)
	c := b.Cards[0]
	if c.Status != "review" || c.Network != "" || c.Account != fixtureAccount || c.Comment != xReaderPost+"\n"+in.sources[1].URL || c.Body != d.Body || len(c.Image) < 1024 || len(r.frames) != 0 || hubArea(c) != "campaigns" || r.allowed(c) != nil {
		t.Fatal("invalid review card", r.allowed(c))
	}
	again := b.campaignInput(r.st.Settings, r.clock)
	if len(again.brief.Signals) != 0 || len(again.brief.Recent) != 1 {
		t.Fatal("ignored recent campaign")
	}
	b.Items[0].Text = "The source changed."
	if r.allowed(c) == nil {
		t.Fatal("changed source allowed")
	}
}

func TestCampaignStaleInputsAndAccount(t *testing.T) {
	skipLegacyContract(t)
	r, in, d := campaignSetup(t)
	b := &r.st.Real
	b.Items[0].Public = false
	b.mergeCampaigns(in, []editor.Campaign{d}, r.st.Settings, r.clock)
	if len(b.Hub.Campaigns) != 0 {
		t.Fatal("private source re-used")
	}
	b.Items[0].Public = true
	b.mergeCampaigns(in, []editor.Campaign{d}, r.st.Settings, r.clock)
	p := Params{Live: true, ID: b.Hub.Campaigns[0].ID}
	r.st.Settings.Account = li + "in/replacement/"
	r.reject(t, "hubCampaign", p)
	r.st.Settings.Account = fixtureAccount
	b.People[2].Muted = true
	r.reject(t, "hubCampaign", p)
	b.People[2].Muted = false
	r.clock = r.clock.Add(73 * time.Hour)
	r.reject(t, "hubCampaign", p)
	if len(b.Cards) != 0 {
		t.Fatal("stale proposal turned into a card")
	}
}

func TestCampaignXAndDailyBudget(t *testing.T) {
	skipLegacyContract(t)
	r, _, d := campaignSetup(t)
	b, cfg := &r.st.Real, &r.st.Settings
	cfg.Account, cfg.XAccount = "", "https://x.com/circleowner"
	in := b.campaignInput(*cfg, r.clock)
	b.mergeCampaigns(in, []editor.Campaign{d}, *cfg, r.clock)
	p := Params{Live: true, ID: b.Hub.Campaigns[0].ID}
	for i := 0; i < 20; i++ {
		if err := b.add(Card{Kind: "comment"}, r.clock); err != nil {
			t.Fatal(err)
		}
	}
	r.reject(t, "hubCampaign", p)
	b.Cards = b.Cards[:19]
	r.do(t, "hubCampaign", p)
	c := b.Cards[19]
	if c.Network != "x" || c.Account != cfg.XAccount || c.Comment != xReaderPost || strings.Contains(c.Body, "https://") || c.validate() != nil {
		t.Fatal("bad X card", c.validate())
	}
}

func TestCampaignLearningAfterRollover(t *testing.T) {
	skipLegacyContract(t)
	r, in, d := campaignSetup(t)
	b := &r.st.Real
	b.mergeCampaigns(in, []editor.Campaign{d}, r.st.Settings, r.clock)
	data, err := r.Handle("hubCampaign", Params{Live: true, ID: b.Hub.Campaigns[0].ID})
	if err != nil || data != b.Cards[0].ID {
		t.Fatal("wrong review target", data, err)
	}
	b.Cards[0].Status = "confirmed"
	b.Cards[0].Permalink = fixturePost
	b.recordChanges(r.clock)
	b.Impact.Posts[impactID(fixturePost)] = impactPost{Reactions: 12, Published: r.clock.UnixMilli()}
	b.Cards = nil
	r.clock = r.clock.Add(24 * time.Hour)
	b.recordChanges(r.clock)
	again := b.campaignInput(r.st.Settings, r.clock)
	if len(again.brief.Signals) != 0 || len(again.brief.Recent) != 1 || !strings.Contains(again.brief.Recent[0], "12 reactions") {
		t.Fatal("lost feedback", again.brief)
	}
	b.recordChanges(r.clock.AddDate(0, 0, 29))
	if len(b.Hub.CampaignHistory) > 0 {
		t.Fatal("retained old campaign")
	}
}

func TestCampaignChannelsAndRedditAge(t *testing.T) {
	skipLegacyContract(t)
	r, _, _ := campaignSetup(t)
	b := &r.st.Real
	b.Items = nil
	b.News[0].Source = "YouTube · One creator"
	b.News = append(b.News, editor.Story{Source: "YouTube · Another creator", Title: "Are predictable bills worth the premium?", URL: "https://example.org/other", Published: r.clock})
	if in := b.campaignInput(r.st.Settings, r.clock); len(in.brief.Signals) != 0 {
		t.Fatal("same channel accepted")
	}
	b.News = append(b.News, editor.Story{Source: "Reddit · Test", Title: "Looking for a compute provider", URL: "https://example.org/another", Published: r.clock.Add(-47 * time.Hour)})
	in := b.campaignInput(r.st.Settings, r.clock)
	if len(in.brief.Signals) != 3 || in.brief.Signals[1].Channel != "Reddit" || in.sources[0].URL == in.sources[2].URL {
		t.Fatal("missing channel diversity", in.brief)
	}
	if later := b.campaignInput(r.st.Settings, r.clock.Add(2*time.Hour)); len(later.brief.Signals) != 0 {
		t.Fatal("expired Reddit evidence")
	}
}
