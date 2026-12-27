package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

// Reconstruct two prior confirmed actions and an incoming comment through
// their normal ledger hooks. The next day's queue no longer contains them.
func followRig(t *testing.T) *approvalRig {
	t.Helper()
	r, _ := ideaSetup(t)
	planningOwner(t, r)
	b := &r.st.Real
	posted := r.clock.Add(-40 * time.Hour)
	reacted := posted.Add(3 * time.Hour)
	replied := reacted.Add(time.Hour)
	b.Items[0].Text = "GTA 6 release moved again. Does it change the economics of hardware upgrades?"
	b.Items = append(b.Items,
		Observation{Kind: "own", Author: "Owner", Profile: fixtureAccount, ID: "my-post", URL: fixturePost, Text: "The GTA 6 release is the wrong deadline for your hardware roadmap.", Date: posted.Format(time.RFC3339), Seen: posted.UnixMilli(), Public: true},
		Observation{Kind: "comment", Author: "Casey", Profile: b.People[0].Profile, ID: "their-reply", URL: fixturePost + "?commentUrn=urn:li:comment:(activity:1234567890,234)", Text: "How should hardware makers approach this?", Date: reacted.Format(time.RFC3339), Seen: reacted.UnixMilli(), Public: true},
	)
	b.People[0].Note = "PRIVATE contact notes"
	b.People[0].Star = true
	b.Cards = []Card{
		{ID: "mine", Status: "confirmed", Kind: "post", Account: fixtureAccount, Permalink: fixturePost, Created: posted.UnixMilli(), Day: day(posted), Body: b.Items[1].Text},
		{ID: "reply", Status: "confirmed", Kind: "reply", Profile: b.People[0].Profile, Account: fixtureAccount, Name: "Casey", Day: day(replied), Created: replied.UnixMilli(), URL: b.Items[2].URL, Permalink: fixturePost + "?commentUrn=urn:li:comment:(activity:1234567890,235)", Body: "A useful comparison is life before the change. PRIVATE detail."},
	}
	b.recordChanges(replied)
	b.Cards = nil
	return r
}

func followDraft(brief editor.IdeaBrief) []editor.Idea {
	return []editor.Idea{{PersonID: brief.People[0].ID, SourceID: brief.Sources[0].ID, Channel: "email", Subject: "Would you wait for the next release?", Body: "Hi Casey,\n\nI wonder if a moving deadline makes a hardware upgrade harder to justify. Would it change your answer?", Scenario: "A fresh release date", Reason: "Another perspective on upgrade timing."}}
}

func TestFollowThroughPostReplyAndNewStory(t *testing.T) {
	skipLegacyContract(t)
	r := followRig(t)
	b := &r.st.Real
	calls := 0
	writer := planFixture(func(brief editor.IdeaBrief) []editor.Idea {
		calls++
		if len(brief.People) != 1 || brief.People[0].ID != "dest" || !strings.Contains(brief.People[0].Context, "GTA 6 release") || strings.Contains(brief.People[0].Context, "PRIVATE") || len(brief.Sources) != 1 || brief.Sources[0].Channel != "X" {
			t.Fatal(brief)
		}
		return followDraft(brief)
	})
	for i := 0; i < 2; i++ {
		if err := r.continueConversation(context.Background(), r.clock, writer); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || len(b.Cards) != 1 || len(r.frames) > 0 {
		t.Fatal(calls, len(b.Cards), len(r.frames))
	}
	c := b.Cards[0]
	if c.Status != "review" || c.Approved != 0 || c.Idea == nil || c.Idea.Exchange == "" || c.Account != r.st.Settings.Email || c.Name != "casey@example.org" || !strings.HasSuffix(c.Body, xReaderPost) || r.allowed(c) != nil {
		t.Fatal("not a bound review card", c, r.allowed(c))
	}
	b.relationEntry("Gmail", "reply-2", c.Name, "in", "Actually I have a different question.", "", r.clock.Add(-time.Hour))
	if r.allowed(c) == nil || len(r.frames) != 0 {
		t.Fatal("newer response did not retire the suggested follow-up")
	}
}

func TestFollowThroughNeedsSpecificFreshEvidenceAndRoom(t *testing.T) {
	skipLegacyContract(t)
	for _, condition := range []string{"private", "removed", "unconfirmed", "too-old", "too-soon", "muted", "off", "waiting", "declined", "recent-share", "newer-message", "renamed-account", "full", "paused", "generic", "owner-changed"} {
		t.Run(condition, func(t *testing.T) {
			r := followRig(t)
			b := &r.st.Real
			switch condition {
			case "private":
				b.Items[0].Public = false
			case "removed":
				b.Items[1].Public = false
			case "unconfirmed":
				d := b.Impact.Cards["mine"]
				d.Status = "unknown"
				b.Impact.Cards["mine"] = d
			case "too-old":
				b.Items[0].Date = r.clock.Add(-60 * time.Hour).Format(time.RFC3339)
			case "too-soon":
				b.Relations.Entries[0].At = r.clock.Add(-time.Hour).UnixMilli()
			case "muted":
				b.People[0].Muted = true
			case "off":
				b.Agent.Off = true
			case "waiting":
				b.Cards = []Card{{Kind: "email", Name: b.People[0].Email, Status: "unknown"}}
			case "declined":
				b.Cards = []Card{{Day: day(r.clock), Kind: "post", Comment: xReaderPost + "#fragment", Status: "denied"}}
			case "recent-share":
				b.Ideas.Seen = map[string]int64{"dest": r.clock.Add(-48 * time.Hour).UnixMilli()}
			case "newer-message":
				b.relationEntry("Gmail", "new", b.People[0].Email, "in", "Thanks for the update!", "", r.clock.Add(-time.Hour))
			case "renamed-account":
				b.People[0].Profile = li + "in/another/"
			case "full":
				b.Review.Minutes = 1
				for i := 0; i < 4; i++ {
					if err := b.add(Card{Kind: "post"}, r.clock); err != nil {
						t.Fatal(err)
					}
				}
			case "paused":
				r.st.Paused = true
			case "generic":
				b.Items[0].Text = "AI & machine learning"
				b.Items[1].Text = "AI & machine learning"
			case "owner-changed":
				b.Items[1].Profile = li + "in/another/"
			}
			if err := r.continueConversation(context.Background(), r.clock, planFixture(func(brief editor.IdeaBrief) []editor.Idea { t.Fatal("unwarranted request", brief); return nil })); err != nil || len(r.frames) != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestFollowThroughWriterCanAbstainAndCannotRedirect(t *testing.T) {
	skipLegacyContract(t)
	for _, change := range []string{"abstain", "identity", "message", "source", "recipient", "paused", "role", "subject"} {
		t.Run(change, func(t *testing.T) {
			r := followRig(t)
			b := &r.st.Real
			calls := 0
			writer := planFixture(func(brief editor.IdeaBrief) []editor.Idea {
				calls++
				d := followDraft(brief)
				switch change {
				case "abstain":
					return nil
				case "identity":
					r.st.Settings.Account = li + "in/alice/"
				case "message":
					b.relationEntry("Gmail", "late", b.People[0].Email, "in", "Just replied.", "", r.clock)
				case "source":
					b.Items[0].Text = "Something else."
				case "recipient":
					d[0].PersonID = "author"
				case "paused":
					r.st.Paused = true
				case "role":
					d[0].Channel = "post"
				case "subject":
					d[0].Subject = "No\nCc: fake@example.org"
				}
				return d
			})
			for i := 0; i < 2; i++ {
				if err := r.continueConversation(context.Background(), r.clock, writer); err != nil {
					t.Fatal(err)
				}
			}
			if calls != 1 || len(b.Cards) > 0 || len(r.frames) > 0 {
				t.Fatal(calls, len(b.Cards), len(r.frames))
			}
		})
	}
}

func TestFollowThroughCampaignPromotion(t *testing.T) {
	skipLegacyContract(t)
	for _, mode := range []string{"ready", "stale", "hidden", "budget", "slot", "off", "duplicate", "x"} {
		t.Run(mode, func(t *testing.T) {
			r, in, d := campaignSetup(t)
			b, cfg := &r.st.Real, &r.st.Settings
			if mode == "x" {
				cfg.Account = ""
				cfg.XAccount = "https://x.com/owner"
				cfg.XWrite = true
				cfg.XPosts = 1
				in = b.campaignInput(*cfg, r.clock)
			}
			b.mergeCampaigns(in, []editor.Campaign{d}, *cfg, r.clock)
			switch mode {
			case "stale":
				b.Items[0].Public = false
			case "hidden":
				p := b.Hub.Campaigns[0]
				b.Hub.Marks = map[string]hubMark{relKey("campaigns", p.ID, p.Draft.Title, p.Draft.Why): {Hidden: true, At: r.clock.UnixMilli()}}
			case "budget":
				b.Review.Minutes = 1
				for i := 0; i < 4; i++ {
					if err := b.add(Card{Kind: "message"}, r.clock); err != nil {
						t.Fatal(err)
					}
				}
			case "slot":
				_ = b.add(approvalPost(), r.clock)
			case "off":
				b.Agent.Off = true
			case "duplicate":
				_ = b.add(Card{Kind: "message", Idea: &ideaBinding{URL: b.News[0].URL}}, r.clock)
			}
			before := len(b.Cards)
			for i := 0; i < 2; i++ {
				if err := r.followThrough(context.Background(), r.clock); err != nil {
					t.Fatal(err)
				}
			}
			if len(r.frames) > 0 {
				t.Fatal("published")
			}
			if mode != "ready" && mode != "x" {
				if len(b.Cards) != before {
					t.Fatal("unexpected campaign")
				}
				return
			}
			if len(b.Cards) != 1 || b.Cards[0].Campaign == nil || b.Cards[0].Account != in.account || b.Cards[0].Network != in.network || b.Cards[0].Status != "review" || len(b.Hub.Campaigns) != 0 {
				t.Fatal("not a single campaign for review", len(b.Cards))
			}
		})
	}
}

func TestFollowThroughPrivateSourceAndNewerMail(t *testing.T) {
	skipLegacyContract(t)
	r, p := ideaSetup(t)
	planningOwner(t, r)
	b := &r.st.Real
	b.Items[0].Text = "Where should readers look for serverless capacity benchmarks?"
	b.relationEntry("Gmail", "saved", b.People[0].Email, "out", "My private project involves serverless capacity benchmarks.", "", r.clock.Add(-36*time.Hour))
	if err := r.continueConversation(context.Background(), r.clock, planFixture(func(brief editor.IdeaBrief) []editor.Idea {
		if len(brief.People) != 1 || brief.People[0].ID != p.OtherID || strings.Contains(brief.People[0].Context, "private project") || !strings.Contains(brief.People[0].Context, "Gmail") {
			t.Fatal(brief)
		}
		v := followDraft(brief)
		v[0].Channel = "message"
		v[0].Subject = ""
		v[0].Body = "Is peak demand the right baseline for those comparisons?"
		return v
	})); err != nil {
		t.Fatal(err)
	}
	if len(b.Cards) != 1 || b.Cards[0].Kind != "message" || b.Cards[0].Profile != b.People[0].Profile || r.allowed(b.Cards[0]) != nil {
		t.Fatal("missing source-linked LinkedIn message")
	}
	b.relationEntry("Gmail", "later", b.People[0].Email, "in", "Already resolved, thanks!", "", r.clock)
	r.expireStaleDrafts(r.clock)
	if b.Cards[0].Status != "closed" || len(r.frames) > 0 {
		t.Fatal("follow-up survived a new exchange")
	}
}

func TestFollowThroughHonorsHiddenIdeaAndTrackedLinks(t *testing.T) {
	r, _ := ideaSetup(t)
	b := &r.st.Real
	src := b.ideaSources(r.clock)[0]
	for _, o := range r.view()["Hub"].(hubState).Items {
		if o.Area == "ideas" && o.ID == src.ID {
			b.Hub.Marks = map[string]hubMark{o.Key: {Hidden: true, At: r.clock.UnixMilli()}}
		}
	}
	if !b.shareTaken(src, r.clock) {
		t.Fatal("hidden source eligible for automatic sharing")
	}
	b.Hub.Marks = nil
	if b.shareTaken(src, r.clock) {
		t.Fatal("restored source missing")
	}
	b.Cards = []Card{{Day: day(r.clock), Kind: "post", Status: "denied", URL: src.URL + "?utm_medium=app#tracking"}}
	if !b.shareTaken(src, r.clock) {
		t.Fatal("tracking parameters defeated duplicate detection")
	}
}
