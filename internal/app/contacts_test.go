package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/local/circle/internal/gmail"
)

const contactProfile = li + "in/dana-holt/"

func contactBoard() (Board, time.Time) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	return Board{People: []Person{
		{ID: "profile", Name: "Dana Holt", Profile: contactProfile, Note: "Worked on open source", Checked: 123, LastTag: 135, LastTouch: 12},
		{ID: "mail", Name: "D. Holt", Email: "dana@example.com", Note: "Project reunion in spring", Star: true, LastTouch: 20},
		{ID: "twin", Name: "Dana Holt", Profile: li + "in/another-person/"},
	}}, now
}

func TestContactMergeAndSplit(t *testing.T) {
	for _, first := range []bool{false, true} {
		for _, emailStar := range []bool{false, true} {
			b, now := contactBoard()
			b.People[1].Muted = true
			m := Params{ID: "profile", OtherID: "mail"}
			if first {
				m.ID, m.OtherID = m.OtherID, m.ID
			}
			if err := b.contactAction("merge", m, now); err != nil {
				t.Fatal(err)
			}
			if len(b.People) != 2 || b.contactIndex("mail") != -1 || b.contactIndex("twin") == -1 {
				t.Fatal(b.People)
			}
			p := b.People[b.contactIndex("profile")]
			if !p.Star || p.Profile != contactProfile || p.Email != "dana@example.com" || p.LastTouch != 20 || p.LastTag != 135 || !p.Muted || p.Checked != 123 {
				t.Fatal(p)
			}
			if !b.isMuted(li+"in/DANA-HOLT/", "") || !b.isMuted("", "Dana@Example.com") || b.isMuted(b.People[1].Profile, "") {
				t.Fatal("mute applied to wrong identity")
			}
			if err := b.contactAction("split", Params{ID: "profile", Allow: emailStar}, now); err != nil {
				t.Fatal(err)
			}
			a, m2 := b.People[b.contactIndex("profile")], b.People[b.contactIndex("mail")]
			if a.Note != "Worked on open source" || m2.Note != "Project reunion in spring" || a.Star == emailStar || m2.Star != emailStar || a.Email != "" || !a.Muted || !m2.Muted || a.LastTouch != 12 || m2.LastTouch != 20 || m2.Name != "D. Holt" || a.LastTag != 135 || m2.LastTag != 0 || m2.Profile != "" || m2.Checked != 0 {
				t.Fatalf("%+v %+v", a, m2)
			}
		}
	}
}

func TestContactNoGuessedIdentity(t *testing.T) {
	b, now := contactBoard()
	for _, m := range []Params{{ID: "profile", OtherID: "profile"}, {ID: "profile", OtherID: "twin"}, {ID: "profile", OtherID: "mail", Email: "other@example.com"}, {ID: "profile", OtherID: "unknown"}} {
		if b.contactAction("merge", m, now) == nil || len(b.People) != 3 {
			t.Fatal(m)
		}
	}
	if b.contactAction("split", Params{ID: "mail"}, now) == nil {
		t.Fatal("split a single identity")
	}
	if b.contactAction("cadence", Params{ID: "mail", Cadence: 30}, now) == nil || b.contactAction("cadence", Params{ID: "profile", Cadence: -1}, now) == nil {
		t.Fatal("bad cadence accepted")
	}
}

func TestContactInvalidation(t *testing.T) {
	b, now := contactBoard()
	b.Cards = []Card{
		{ID: "m", Kind: "message", Status: "approved", Profile: contactProfile, ApprovedHash: "x", At: 123},
		{ID: "p", Kind: "post", Status: "approved", MentionName: "Dana Holt", MentionURL: contactProfile, Body: "The point.\n\n@Dana Holt, what would you add?", ApprovedHash: "y", Rev: 5},
		{ID: "e", Kind: "email", Mail: &gmail.Message{From: "dana@example.com"}, Status: "approved", ApprovedHash: "z"},
		{ID: "c", Kind: "reply", Profile: contactProfile, Status: "unknown"},
		{ID: "o", Kind: "reply", Name: "Dana Holt", Profile: b.People[2].Profile, Status: "approved"},
		{ID: "s", Kind: "reply", Profile: contactProfile, Status: "sending"},
	}
	merge := Params{ID: "profile", OtherID: "mail"}
	if b.contactAction("merge", merge, now) == nil || b.Cards[0].ApprovedHash != "x" {
		t.Fatal("changed during a send")
	}
	b.Cards[5].Status = "confirmed"
	if err := b.contactAction("merge", merge, now); err != nil {
		t.Fatal(err)
	}
	x := b.Cards
	if x[0].Status != "closed" || x[0].At != 0 || x[0].ApprovedHash != "" || x[1].ApprovedHash != "" || x[1].Status != "review" || x[1].Body != "The point." || x[1].Rev != 6 || x[1].MentionURL != "" || x[2].Status != "closed" || x[3].Status != "unknown" || x[4].Status != "approved" || x[5].Status != "confirmed" {
		t.Fatal(x)
	}
}

func TestContactConfirmedOnly(t *testing.T) {
	b, now := contactBoard()
	for i := range b.People {
		b.People[i].LastTouch = 0
	}
	b.Cards = []Card{
		{ID: "c", Kind: "reaction", Profile: contactProfile, Status: "confirmed", Day: day(now)},
		{ID: "m", Kind: "message", Profile: contactProfile, Status: "unknown", Day: day(now)},
		{ID: "e", Kind: "email", Mail: &gmail.Message{From: "dana@example.com"}, Status: "confirmed", Day: day(now)},
	}
	b.recordTouches(now)
	if b.People[0].LastTouch != 0 || b.People[1].LastTouch != now.UnixMilli() {
		t.Fatal(b.People)
	}
	b.Cards[1].Status = "confirmed"
	b.recordTouches(now.Add(time.Hour))
	b.recordTouches(now.Add(2 * time.Hour))
	if b.People[0].LastTouch != now.Add(time.Hour).UnixMilli() || b.People[1].LastTouch != now.UnixMilli() || b.People[2].LastTouch != 0 {
		t.Fatal(b.People)
	}
}

func TestContactCadenceAndMute(t *testing.T) {
	skipLegacyContract(t)
	b, now := contactBoard()
	p := &b.People[0]
	p.LastTouch = 0
	if err := b.contactAction("cadence", Params{ID: p.ID, Cadence: 30}, now); err != nil {
		t.Fatal(err)
	}
	due := now.AddDate(0, 0, 30)
	b.reconnectDue(fixtureAccount, due.Add(-time.Minute))
	if len(b.Cards) != 0 {
		t.Fatal("early")
	}
	b.reconnectDue(fixtureAccount, due)
	b.reconnectDue(fixtureAccount, due)
	if len(b.Cards) != 1 || b.Cards[0].Status != "review" || strings.Contains(b.Cards[0].Body, p.Note) || b.socialCheck(b.Cards[0]) != nil {
		t.Fatal(b.Cards)
	}
	b.Cards = nil
	b.reconnectDue(fixtureAccount, due.Add(24*time.Hour))
	if len(b.Cards) != 0 {
		t.Fatal("proposal repeated")
	}
	b.reconnectDue(fixtureAccount, due.AddDate(0, 0, 30))
	if len(b.Cards) != 1 {
		t.Fatal("future cadence lost")
	}
	if err := b.contactAction("cadence", Params{ID: "profile", Cadence: 30, Muted: true}, due); err != nil {
		t.Fatal(err)
	}
	if b.Cards[0].Status != "closed" || b.socialCheck(b.Cards[0]) == nil {
		t.Fatal(b.Cards)
	}
	b.reconnectDue(fixtureAccount, due.AddDate(0, 0, 90))
	if len(b.Cards) != 1 {
		t.Fatal("muted person received a new suggestion")
	}
}

func TestContactSharedPublicTopicAndCap(t *testing.T) {
	skipLegacyContract(t)
	b, now := contactBoard()
	p := &b.People[0]
	p.Cadence = 14
	p.Note = ""
	b.Items = []Observation{
		{Kind: "own", Profile: fixtureAccount, URL: fixturePost, Text: "Data privacy review", Date: now.Format(time.RFC3339), Public: true},
		{Kind: "post", Profile: p.Profile, URL: li + "feed/update/urn:li:activity:999888777/", Text: "Privacy and consent", Date: now.Format(time.RFC3339)},
	}
	b.reconnectDue(fixtureAccount, now)
	if len(b.Cards) != 0 {
		t.Fatal("nonpublic evidence supported draft")
	}
	b.Items[1].Public = true
	for i := 0; i < 16; i++ {
		_ = b.add(Card{Kind: "message"}, now)
	}
	b.reconnectDue(fixtureAccount, now)
	if len(b.Cards) != 16 {
		t.Fatal("used a reserved slot")
	}
	b.Cards = nil
	b.reconnectDue(fixtureAccount, now)
	if len(b.Cards) != 1 || !strings.Contains(b.Cards[0].Body, "Data privacy") {
		t.Fatal(b.Cards)
	}
}

func TestContactRepeatDeclineDelay(t *testing.T) {
	skipLegacyContract(t)
	for _, answer := range []string{"denied", "confirmed"} {
		b, now := contactBoard()
		b.People[0].Cadence = 14
		n := 1
		if answer == "denied" {
			n = 2
		}
		for i := 0; i < n; i++ {
			b.reconnectDue(fixtureAccount, now)
			if len(b.Cards) != 1 {
				t.Fatal("expected check-in")
			}
			b.Cards[0].Status = answer
			b.recordTouches(now)
			b.recordTouches(now)
			b.Cards = nil
			now = now.AddDate(0, 0, 14)
		}
		b.reconnectDue(fixtureAccount, now)
		if len(b.Cards) != 0 {
			t.Fatal("premature reminder")
		}
		b.reconnectDue(fixtureAccount, now.AddDate(0, 0, 14))
		if len(b.Cards) != 1 {
			t.Fatal("reminder did not resume")
		}
	}
}

const contactXProfile = "https://x.com/dana_holt"

func contactXBoard() (Board, time.Time) {
	b, now := contactBoard()
	b.People[0].Cadence = 30
	b.People = append(b.People, Person{ID: "x1", Name: "Dana on X", XProfile: contactXProfile, XChecked: 413, Following: true, Follower: true, Star: true, Note: "Met at a launch", LastTouch: 17})
	return b, now
}

func TestContactThreeChannelRoundTrip(t *testing.T) {
	for _, order := range [][]string{
		{"profile", "x1", "mail"}, {"profile", "mail", "x1"}, {"mail", "x1", "profile"},
		{"mail", "profile", "x1"}, {"x1", "profile", "mail"}, {"x1", "mail", "profile"},
	} {
		for _, firstSplit := range []string{"linkedin", "x", "email"} {
			t.Run(strings.Join(order, "_")+"_split_"+firstSplit, func(t *testing.T) {
				b, now := contactXBoard()
				b.People[1].Muted = true
				merge := func(a, other string) {
					t.Helper()
					if err := b.contactAction("merge", Params{ID: a, OtherID: other}, now); err != nil {
						t.Fatal(err)
					}
				}
				merge(order[0], order[1])
				first := order[0]
				if b.contactIndex(first) < 0 {
					first = order[1]
				}
				merge(first, order[2])
				if len(b.People) != 2 || b.contactIndex("profile") < 0 {
					t.Fatal(b.People)
				}
				p := b.People[b.contactIndex("profile")]
				if !p.Following || !p.Follower || p.XProfile != contactXProfile || p.XChecked != 413 || p.Checked != 123 || !p.Star || !p.Muted || p.LastTouch != 20 || p.Cadence != 30 || len(p.LinkedOrigin.Parts) != 3 {
					t.Fatal(p)
				}
				if !b.isMuted("https://x.com/Dana_Holt", "") || !b.isMuted(contactProfile, "") || b.isMuted("https://x.com/dana", "") || b.isMuted(li+"in/dana_holt/", "") {
					t.Fatal("mute lost or leaked")
				}
				// Persistence must not discard channel provenance.
				data, err := json.Marshal(b)
				if err != nil {
					t.Fatal(err)
				}
				b = Board{}
				if err := json.Unmarshal(data, &b); err != nil {
					t.Fatal(err)
				}
				b.Cards = []Card{{Network: "x", Kind: "comment", ID: "reply-on-x", Profile: contactXProfile, Status: "confirmed", Day: day(now)}}
				b.recordTouches(now)
				if b.Last[touchKey(contactXProfile, "")] != now.UnixMilli() || b.Last[touchKey(contactProfile, "")] != 0 || b.Last[touchKey("", "dana@example.com")] != 0 {
					t.Fatal("X reply recorded on a different channel")
				}
				if err := b.contactAction("split", Params{ID: "profile", Network: firstSplit, Source: "both"}, now); err != nil {
					t.Fatal(err)
				}
				for _, pair := range b.People {
					if pair.LinkedOrigin != nil {
						if err := b.contactAction("split", Params{ID: pair.ID, Source: "both"}, now); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
				if len(b.People) != 4 || b.contactIndex("profile") < 0 || b.contactIndex("mail") < 0 || b.contactIndex("x1") < 0 {
					t.Fatal(b.People)
				}
				liPerson, m, x := b.People[b.contactIndex("profile")], b.People[b.contactIndex("mail")], b.People[b.contactIndex("x1")]
				if x.LastTouch != now.UnixMilli() || x.Profile != "" || x.Email != "" || x.LastTag != 0 || x.Checked != 0 || x.Cadence != 0 || !x.Following || !x.Follower || x.XChecked != 413 || x.Name != "Dana on X" || x.Note != "Met at a launch" || x.XProfile != contactXProfile {
					t.Fatal(x)
				}
				if liPerson.XProfile != "" || liPerson.LastTouch != 12 || liPerson.Name != "Dana Holt" || liPerson.Note != "Worked on open source" || liPerson.Cadence != 30 || liPerson.LastTag != 135 || liPerson.Checked != 123 || liPerson.XChecked != 0 || liPerson.Follower {
					t.Fatal(liPerson)
				}
				if m.XProfile != "" || m.XChecked != 0 || m.Following || m.Note != "Project reunion in spring" || m.Name != "D. Holt" || m.LastTouch != 20 || m.Email != "dana@example.com" {
					t.Fatal(m)
				}
				for _, q := range []Person{x, liPerson, m} {
					if !q.Muted || !q.Star || q.LinkedOrigin != nil {
						t.Fatal(q)
					}
				}
			})
		}
	}
}

func TestContactXIdentityGuards(t *testing.T) {
	b, now := contactXBoard()
	b.People = append(b.People, Person{ID: "x2", XProfile: "https://x.com/other", Name: "Dana on X"})
	b.Cards = []Card{
		{Network: "x", Kind: "comment", Profile: contactXProfile, Status: "approved", ApprovedHash: "pending", At: 100},
		{Network: "x", Kind: "comment", Profile: "https://x.com/other", Status: "approved", ApprovedHash: "untouched"},
		{Kind: "message", Profile: contactProfile, Status: "review"},
	}
	for _, p := range []Params{
		{ID: "x1", OtherID: "x2"},
		{ID: "x1", OtherID: "profile", XProfile: "https://x.com/other"},
		{ID: "x1", OtherID: "profile", Profile: contactProfile, Kind: "verified"},
	} {
		if b.contactAction("merge", p, now) == nil || len(b.People) != 5 || b.Cards[0].Status != "approved" {
			t.Fatal("bad merge accepted", p)
		}
	}
	if b.contactAction("cadence", Params{ID: "x1", Cadence: 30}, now) == nil {
		t.Fatal("X-only contact accepted private LinkedIn cadence")
	}
	if err := b.contactAction("cadence", Params{ID: "x1", Kind: "verified", XProfile: contactXProfile, Muted: true}, now); err != nil {
		t.Fatal(err)
	}
	if b.Cards[0].Status != "closed" || b.Cards[0].ApprovedHash != "" || b.Cards[0].At != 0 || b.Cards[1].ApprovedHash != "untouched" || b.Cards[2].Status != "review" {
		t.Fatal(b.Cards)
	}
	if err := b.contactAction("merge", Params{ID: "x1", OtherID: "profile", Kind: "verified", Profile: contactProfile, XProfile: contactXProfile}, now); err != nil {
		t.Fatal(err)
	}
	if b.Cards[2].Status != "closed" {
		t.Fatal("pending LinkedIn outreach survived merge")
	}
	if b.contactAction("split", Params{ID: "profile", Network: "email"}, now) == nil {
		t.Fatal("detached an absent identity")
	}
	if err := b.contactAction("split", Params{ID: "profile", Network: "x", Allow: true}, now); err != nil {
		t.Fatal(err)
	}
	if !b.People[b.contactIndex("x1")].Star || b.People[b.contactIndex("profile")].Star {
		t.Fatal("Tier 1 star moved to wrong profile")
	}
}

func TestContactOlderPairCanAddX(t *testing.T) {
	b, now := contactXBoard()
	p := &b.People[0]
	p.Email, p.Note, p.LastTouch = "dana@example.com", "Old profile note\n\nOld mail note", 20
	p.LinkedOrigin = &ContactOrigins{MailID: "mail", MailName: "D. Holt", ProfileNote: "Old profile note", MailNote: "Old mail note", MailTouch: 20, ProfileTouch: 12}
	b.People = append(b.People[:1], b.People[2:]...)
	if err := b.contactAction("merge", Params{ID: "profile", OtherID: "x1"}, now); err != nil {
		t.Fatal(err)
	}
	if err := b.contactAction("split", Params{ID: "profile", Network: "email"}, now); err != nil {
		t.Fatal(err)
	}
	m := b.People[b.contactIndex("mail")]
	if m.Note != "Old mail note" || m.LastTouch != 20 || m.Name != "D. Holt" {
		t.Fatal(m)
	}
	p = &b.People[b.contactIndex("profile")]
	p.Note = "Only the edited note may survive"
	if err := b.contactAction("split", Params{ID: "profile", Network: "x"}, now); err != nil {
		t.Fatal(err)
	}
	if b.People[b.contactIndex("profile")].Note != "Only the edited note may survive" || b.People[b.contactIndex("x1")].Note != "" {
		t.Fatal("stale notes restored")
	}
}
