package app

import (
	"encoding/json"
	"github.com/local/circle/internal/editor"
	"testing"
)

func TestPrivateTasteLibrary(t *testing.T) {
	f := FormatLog{}
	f.remember(conceptSession{ID: "first", Topic: "Automation", CreativeRound: editor.CreativeRound{Ideas: []editor.Concept{{Kind: "gif", Title: "A queue", Query: "slow clap"}}, Pick: 0}})
	p := Params{ID: "first", Posts: 1, Data: "AbC123", Note: "Keep it understated", Live: true}
	if e := f.rate(p); e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(f)
	var restored FormatLog
	if json.Unmarshal(data, &restored) != nil || len(restored.Taste) != 1 || restored.Taste[0].Like || restored.Taste[0].Asset != "AbC123" || restored.examples()[0].Asset != "" || restored.examples()[0].Idea.Query != "slow clap" {
		t.Fatal("rating did not round trip or forwarded asset ID")
	}
	p.Allow = true
	if e := restored.rate(p); e != nil || len(restored.Taste) != 1 || !restored.examples()[0].Like {
		t.Fatal(e)
	}
	p.Posts = 2
	if restored.rate(p) == nil {
		t.Fatal("rated a missing idea")
	}
	p.Posts = 1
	p.Clear = true
	if restored.rate(p) != nil || len(restored.examples()) != 0 || len(restored.Items) != 0 {
		t.Fatal("rating changed a draft or was not removed")
	}
	if conceptKey("a", "b", "c", "x") == conceptKey("a", "b", "d", "x") {
		t.Fatal("wrong audience")
	}
}
