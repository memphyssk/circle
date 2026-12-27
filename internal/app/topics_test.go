package app

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/local/circle/internal/editor"
)

func TestTopicWindowsAndPeople(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	post := func(id, name, profile, text string, age time.Duration) Observation {
		return Observation{ID: id, Kind: "post", Author: name, Profile: profile, Date: now.Add(-age).Format(time.RFC3339), Text: text}
	}
	items := []Observation{
		post("a", "Maya", "https://www.linkedin.com/in/mc/", "Orbit 2. The Nobel Prize", 5*time.Hour),
		post("b", "Maya Chen", "https://www.linkedin.com/in/mc", "Orbit 2", time.Hour),
		post("c", "  MAYA  ", "", "Orbit 2", 4*time.Hour),
		post("d", "Sam", "", "Orbit 2. The Nobel Prize", topicWindow-time.Second),
		post("e", "Maya", "", "Orbit 2", topicWindow),
		post("f", "Sam", "", "Vertex IPO", 2*topicWindow-time.Second),
		post("g", "Jane", "", "Orbit 2", 2*topicWindow),
		post("h", "James", "", "Orbit 2", -time.Second),
		{ID: "i", Kind: "post", Author: "Helen", Date: "2026-01-01", Text: "Orbit 2"},
		{ID: "j", Kind: "post", Author: "Sam", Text: "Orbit 2"},
		{ID: "k", Kind: "post", Author: "Jo", Text: "Orbit 2"},
		{ID: "l", Kind: "post", Author: "Jen", Text: "Orbit 2", Date: "Feb 30"},
		{ID: "m", Kind: "post", Author: "Sam", Text: "#KernelPrize"},
	}
	original := slices.Clone(items)
	got := topics(items, now)
	if len(got) != 3 || got[0].Name != "Orbit 2" || got[1].Name != "Nobel Prize" || got[2].Name != "Kernel Prize" {
		t.Fatalf("subjects: %+v", got)
	}
	x := got[0]
	if x.Now != 3 || x.Before != 1 || x.Matched != 2 || len(x.Evidence) != 3 || len(x.Undated) != 1 || x.Undated[0].ID != "k" {
		t.Fatalf("window counts: %+v", x)
	}
	for i, id := range []string{"i", "b", "d"} {
		if x.Evidence[i].ID != id {
			t.Errorf("evidence: %+v", x.Evidence)
		}
	}
	if got[2].Now != 0 || got[2].Before != 0 || got[2].Matched != 2 || len(got[2].Undated) != 1 || len(got[2].Evidence) != 0 {
		t.Errorf("undated signal counted: %+v", got[2])
	}
	if !reflect.DeepEqual(items, original) {
		t.Error("original observations changed")
	}
}

func TestTopicPrivacyAndProvenance(t *testing.T) {
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	add := func(kind, name, text string) Observation {
		return Observation{Kind: kind, Author: name, Text: text, Date: "2026-02-01"}
	}
	items := []Observation{
		add("email", "Anne", "Vertex IPO"),
		add("comment", "Anne", "Vertex IPO"),
		add("own", "Anne", "Vertex IPO"),
		add("reshare", "Anne", "Vertex IPO"),
		add("inferred", "Anne", "Vertex IPO"),
		add("quote", "Anne", "Vertex IPO"),
		add("post", "LinkedIn Member", "Vertex IPO"),
		add("post", "Anne", "Reposted from Sam. Vertex IPO!"),
		add("post", "Anne", "Quote: #Vertex IPO"),
		add("post", "Anne", "Репост #Vertex IPO"),
		add("post", "Anne", "RT @sam: #Vertex IPO"),
		add("post", "Jane", "“Vertex IPO”\n> Vertex IPO\nhttps://example.net/hiring\n--\nVertex IPO"),
		add("post", "Sam", "Rust 2. «Vertex IPO»\nKind regards,\n#Vertex IPO"),
		add("post", "Sam", "Rust 2. Rust 2."),
		add("post", "Jane", "Rust 2. One developer. Вакансии Vertex IPO"),
		add("post", "Alex", "ИИ Nobel Prize"),
		add("post", "Alex", "Nobel Prize"),
		add("post", "Alex", "nobel prize"),
	}
	got := topics(items, now)
	if len(got) != 3 || got[0].Name != "Rust 2" || got[0].Now != 2 || got[1].Name != "Nobel Prize" || got[1].Now != 1 || got[2].Name != "Vertex IPO" || got[2].Now != 1 || got[2].Evidence[0].Author != "Jane" {
		t.Fatalf("noise: %+v", got)
	}
}

func TestTopicAmbiguousNames(t *testing.T) {
	items := []Observation{
		{Kind: "post", Author: "Sam", Profile: "https://www.linkedin.com/in/sama/", Text: "#NobelPrize"},
		{Kind: "post", Author: "Sam", Profile: "https://www.linkedin.com/in/samb/", Text: "#NobelPrize"},
		{Kind: "post", Author: "sam", Text: "#NobelPrize"},
	}
	got := topics(items, time.Now())
	if len(got) != 1 || len(got[0].Undated) != 2 {
		t.Fatalf("ambiguous person: %+v", got)
	}
}

func TestSameAuthorComparison(t *testing.T) {
	now := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)
	var items []Observation
	for days, subjects := range map[int]map[string]string{
		2:  {"A": "Nobel Prize", "B": "Nobel Prize", "C": "Cloud costs", "D": "Nobel Prize"},
		31: {"A": "Nobel Prize", "B": "Vertex IPO", "C": "Cloud costs", "E": "Nobel Prize", "F": "Nobel Prize"},
	} {
		for who, text := range subjects {
			items = append(items, Observation{Kind: "post", Author: who, Text: text, Date: now.AddDate(0, 0, -days).Format(time.RFC3339)})
		}
	}
	top := topics(items, now)[0]
	if top.Now != 3 || top.Before != 3 || top.Matched != 3 || top.MatchedBefore != 1 || top.MatchedNow != 2 || top.Unmatched != 3 {
		t.Fatalf("changed coverage distorted the comparison: %+v", top)
	}
}

func TestRankNewsOrderAndIsolation(t *testing.T) {
	skipLegacyContract(t)
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	news := []editor.Story{
		{Title: "Robotics", Published: now.Add(-time.Hour), Score: 900},
		{Title: "Open source desktop", Published: now, Score: 10},
		{Title: "Inside modern Orbit 2", Published: now.Add(-2 * time.Hour)},
		{Title: "Inside modern Orbit 2 tools", Published: now.Add(-time.Hour)},
		{Title: "Accessibility", Published: now.Add(-47 * time.Hour), Score: 10},
	}
	original := slices.Clone(news)
	items := []Observation{
		{Kind: "post", Text: "Orbit 2", Author: "Sam", Date: "2026-01-31"},
		{Kind: "post", Text: "Orbit 2", Author: "Anne", Date: "2026-01-31"},
		{Kind: "post", Text: "Accessibility", Author: "Maya"},
		{Kind: "email", Text: "Open source", Author: "Jo", Date: "2026-01-31"},
	}
	got := rankNews(news, items, now)
	want := []editor.Story{news[3], news[0], news[1], news[4], news[2]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rank: %+v", got)
	}
	if !reflect.DeepEqual(news, original) {
		t.Fatal("feed changed in place")
	}
	got[0].Title = "changed"
	if !reflect.DeepEqual(news, original) {
		t.Fatal("result aliases original feed")
	}
}
