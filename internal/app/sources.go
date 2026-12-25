package app

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/sources"
)

type SourcesLog struct {
	Discovery sourceDiscovery
	Notes     []sourceNote
	Chats     []sourceChat
	Feeds     []sourceFeed
}

type sourceStage struct {
	ID      string
	Live    bool
	Started time.Time
	Buf     []byte
}

type sourceNote struct {
	ID, Title, Text string
	Added           int64
	Rev             int
}
type sourceChat struct {
	ID, Title, Channel, Owner string
	Participants              []string
	Links                     map[string]string
	Items                     []sources.Message
	At                        int64
}
type sourceFeed struct {
	AutoSince, Useful           int64
	ID, Kind, Title, URL, Issue string
	At                          int64
	Items                       []editor.Story
}
type SourceInteraction struct {
	ID, PersonID, Channel, Chat, Author, Text string
	At                                        int64
	Outbound                                  bool
}

// A direct exchange can be attributed only after the user identifies both
// participants. Never infer a person from a display name or from chat titles.
func (b *Board) sourceInteractions(now time.Time) []SourceInteraction {
	known := map[string]bool{}
	for _, p := range b.People {
		known[p.ID] = true
	}
	var out []SourceInteraction
	for _, ch := range b.Sources.Chats {
		if ch.Owner == "" {
			continue
		}
		peer := ""
		if len(ch.Participants) == 2 {
			for _, author := range ch.Participants {
				if author != ch.Owner {
					peer = ch.Links[author]
				}
			}
		}
		for _, m := range ch.Items {
			outbound := m.Author == ch.Owner
			dst := ch.Links[m.Author]
			if outbound {
				dst = peer
			}
			if dst == "" || !known[dst] || m.At > now.UnixMilli() {
				continue
			}
			out = append(out, SourceInteraction{ch.ID + "-" + m.ID, dst, ch.Channel, ch.Title, m.Author, m.Text, m.At, outbound})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

func (b *Board) sourceStories(now time.Time) []editor.Story {
	var out []editor.Story
	seen := map[string]bool{}
	for _, f := range b.Sources.Feeds {
		for _, item := range f.Items {
			if !seen[item.URL] && !item.Published.After(now) && now.Sub(item.Published) <= 48*time.Hour {
				seen[item.URL] = true
				out = append(out, item)
			}
		}
	}
	return out
}

func (f sourceFeed) label() string {
	if f.Title == "" || f.Title == f.Kind {
		return sources.PublicID(f.Kind, f.URL)
	}
	return f.Title
}
func (b *Board) sourcesView(now time.Time) any {
	cards := []Object{}
	for _, note := range b.Sources.Notes {
		cards = append(cards, Object{"ID": note.ID, "Kind": "Note", "Title": note.Title, "At": note.Added, "Rev": note.Rev, "Summary": clip(note.Text, 144)})
	}
	for _, chat := range b.Sources.Chats {
		cards = append(cards, Object{"ID": chat.ID, "Kind": chat.Channel, "Title": chat.Title, "At": chat.At, "Count": len(chat.Items), "Linked": len(chat.Links), "Participants": len(chat.Participants)})
	}
	for _, feed := range b.Sources.Feeds {
		cards = append(cards, Object{"ID": feed.ID, "Kind": feed.Kind, "Title": feed.label(), "At": feed.At, "Count": len(feed.Items), "Issue": feed.Issue, "URL": feed.URL, "AutoSince": feed.AutoSince, "Useful": feed.Useful, "Until": feed.trialEnds()})
	}
	sort.SliceStable(cards, func(i, j int) bool { return cards[i]["At"].(int64) > cards[j]["At"].(int64) })
	return Object{"Records": cards, "Fresh": len(b.sourceStories(now)), "MutedFeeds": b.Sources.Discovery.Muted}
}

func (b *Board) matchesSources(q string) []Object {
	var hits []Object
	q = strings.ToLower(clip(q, 160))
	if q == "" {
		return hits
	}
	hit := func(key, name, txt string) {
		if len(hits) >= 100 {
			return
		}
		low := strings.ToLower(txt)
		n := strings.Index(low, q)
		if n < 0 && !strings.Contains(strings.ToLower(name), q) {
			return
		}
		if n > 0 {
			start := max(0, len([]rune(low[:n]))-45)
			runes := []rune(txt)
			txt = string(runes[min(start, len(runes)):])
		}
		hits = append(hits, Object{"ID": key, "Context": clip(txt, 140)})
	}
	for _, note := range b.Sources.Notes {
		hit(note.ID, note.Title, note.Text)
	}
	for _, chat := range b.Sources.Chats {
		for _, m := range chat.Items {
			before := len(hits)
			hit(chat.ID, chat.Title+" "+m.Author, m.Text)
			if len(hits) > before {
				break
			}
		}
	}
	for _, feed := range b.Sources.Feeds {
		if len(feed.Items) == 0 {
			hit(feed.ID, feed.label(), feed.URL)
		}
		for _, v := range feed.Items {
			before := len(hits)
			hit(feed.ID, feed.label()+" "+feed.URL, v.Title+" "+v.Summary)
			if len(hits) > before {
				break
			}
		}
	}
	return hits
}

func (b *Board) upsertNote(p Params, now time.Time) error {
	title := clip(p.Title, 140)
	if title == "" {
		return errors.New("Add a title.")
	}
	text, e := sources.Document("note.md", []byte(p.Text))
	if e != nil {
		return e
	}
	budget := len(text)
	for _, n := range b.Sources.Notes {
		if n.ID != p.ID {
			budget += len(n.Text)
		}
	}
	if budget > 4<<20 {
		return errors.New("The notebook reached 4 MB. Remove an old document or keep a smaller excerpt.")
	}
	for i, n := range b.Sources.Notes {
		if p.ID != "" && n.ID == p.ID {
			if p.Rev != n.Rev {
				return ErrStale
			}
			b.Sources.Notes[i] = sourceNote{n.ID, title, text, now.UnixMilli(), n.Rev + 1}
			return nil
		}
		if n.Text == text {
			return errors.New("This text is already saved in your notebook.")
		}
	}
	if p.ID != "" {
		return ErrStale
	}
	if len(b.Sources.Notes) >= 75 {
		return errors.New("Remove an old note before adding another.")
	}
	b.Sources.Notes = append(b.Sources.Notes, sourceNote{id(), title, text, now.UnixMilli(), 1})
	return nil
}

func (b *Board) saveChat(kind, title string, c sources.Chat, now time.Time) (Object, error) {
	title = clip(title, 120)
	if title == "" {
		title = clip(c.Name, 120)
	}
	if title == "" {
		return nil, errors.New("Give the chat a short, unique name.")
	}
	identity := strings.ToLower(title)
	if kind == "Telegram" && c.ID != "" {
		identity = "telegram-" + c.ID
	}
	key := sources.Key(kind + "|" + identity)
	log := &b.Sources
	found := slices.IndexFunc(log.Chats, func(s sourceChat) bool { return s.ID == key })
	chat := sourceChat{ID: key, Channel: kind, Title: title, Links: map[string]string{}, At: now.UnixMilli()}
	var old []sources.Message
	if found >= 0 {
		prior := log.Chats[found]
		old = prior.Items
		if kind == "WhatsApp" {
			known := map[string]bool{}
			for _, v := range old {
				known[v.ID] = true
			}
			if !slices.ContainsFunc(c.Messages, func(m sources.Message) bool { return known[m.ID] }) {
				return nil, errors.New("This chat name already exists without overlapping messages. Give the import a unique name.")
			}
		}
		chat.Links = prior.Links
		chat.Owner = prior.Owner
	} else if len(log.Chats) >= 24 {
		return nil, errors.New("Remove an older chat before adding another.")
	}
	var n int
	chat.Items, n = sources.Merge(old, c.Messages)
	users := map[string]bool{}
	for _, m := range chat.Items {
		users[m.Author] = true
	}
	if len(users) > 80 {
		return nil, errors.New("Choose a smaller chat with up to 80 senders.")
	}
	for author := range users {
		chat.Participants = append(chat.Participants, author)
	}
	sort.Strings(chat.Participants)
	for author := range chat.Links {
		if !users[author] {
			delete(chat.Links, author)
		}
	}
	if !users[chat.Owner] {
		chat.Owner = ""
	}
	if found >= 0 {
		log.Chats[found] = chat
	} else {
		log.Chats = append(log.Chats, chat)
	}
	total := 0
	for _, s := range log.Chats {
		for _, m := range s.Items {
			total += len(m.Text) + len(m.Author) + 80
		}
	}
	if total > 6<<20 {
		return nil, errors.New("Imported chats reached 6 MB. Remove older imports to continue.")
	}
	return Object{"ID": key, "Count": len(chat.Items), "Changed": n, "Skipped": c.Skipped, "Truncated": len(c.Messages) > len(chat.Items)}, nil
}

func (b *Board) linkChat(p Params) error {
	for i := range b.Sources.Chats {
		ch := &b.Sources.Chats[i]
		if ch.ID != p.ID {
			continue
		}
		if ch.At != p.At || !slices.Contains(ch.Participants, p.Name) {
			return ErrStale
		}
		if ch.Links == nil {
			ch.Links = map[string]string{}
		}
		if p.Kind == "owner" {
			ch.Owner = p.Name
			delete(ch.Links, p.Name)
			return nil
		}
		if p.Name == ch.Owner {
			return errors.New("Choose another sender as yourself first.")
		}
		if p.OtherID == "" {
			delete(ch.Links, p.Name)
			return nil
		}
		if !slices.ContainsFunc(b.People, func(v Person) bool { return v.ID == p.OtherID }) {
			return ErrStale
		}
		for name, target := range ch.Links {
			if name != p.Name && target == p.OtherID {
				return errors.New("That contact is already linked to another sender in this chat.")
			}
		}
		ch.Links[p.Name] = p.OtherID
		return nil
	}
	return ErrStale
}

// The shell only transmits user-selected bytes. Full paths and filesystem
// reads are deliberately absent from the helper's source commands.
func (a *Engine) sourcesCommand(method string, p Params) (any, error) {
	b := a.st.board()
	now := a.now()
	if a.st.Live != p.Live {
		return nil, ErrStale
	}
	switch method {
	case "sourcesSubscribe":
		if p.Kind == "YouTube" && strings.Contains(p.URL, "@") {
			if !p.Live || a.st.Paused || a.busy["sourcesResolve"] {
				return nil, errors.New("Resolve a channel handle in your active workspace after the current lookup.")
			}
			a.busy["sourcesResolve"] = true
			a.mu.Unlock()
			target, e := sources.ResolveYouTube(context.Background(), p.URL)
			a.mu.Lock()
			delete(a.busy, "sourcesResolve")
			if e != nil {
				return nil, e
			}
			if !a.st.Live || a.st.Paused {
				return nil, ErrStale
			}
			p.URL = target
		}
	case "sourcesSearch":
		return b.matchesSources(p.Text), nil
	case "sourcesShow":
		for _, n := range b.Sources.Notes {
			if n.ID == p.ID {
				return n, nil
			}
		}
		for _, c := range b.Sources.Chats {
			if c.ID == p.ID {
				return c, nil
			}
		}
		for _, f := range b.Sources.Feeds {
			if f.ID == p.ID {
				f.Title = f.label()
				return f, nil
			}
		}
		return nil, ErrStale
	case "sourcesBegin":
		a.sourceImport = &sourceStage{ID: id(), Live: p.Live, Started: now}
		return a.sourceImport.ID, nil
	case "sourcesAbort", "sourcesPart", "sourcesImport":
		st := a.sourceImport
		if st == nil || st.ID != p.ID || st.Live != p.Live || now.Sub(st.Started) > 4*time.Minute {
			return nil, errors.New("Choose the file again. The previous import expired.")
		}
		if method == "sourcesAbort" {
			a.sourceImport = nil
			return true, nil
		}
		if method == "sourcesPart" {
			data, e := base64.StdEncoding.DecodeString(p.Data)
			if e != nil || len(data) > 512<<10 || len(data) == 0 || len(st.Buf) != p.Rev || len(data)+len(st.Buf) > sources.MaxUpload {
				a.sourceImport = nil
				return nil, errors.New("The file was interrupted or exceeded 24 MB.")
			}
			st.Buf = append(st.Buf, data...)
			return len(st.Buf), nil
		}
		a.sourceImport = nil
		if len(st.Buf) == 0 || p.Rev != len(st.Buf) {
			return nil, errors.New("Incomplete file. Choose the original export again.")
		}
		var parsed sources.Chat
		var err error
		switch p.Kind {
		case "Telegram":
			parsed, err = sources.Telegram(st.Buf)
		case "WhatsApp":
			parsed, err = sources.WhatsAppFile(p.Name, st.Buf, p.Style)
		case "Note":
			text, e := sources.Document(filepath.Base(p.Name), st.Buf)
			if e != nil {
				return nil, e
			}
			return Object{"Text": text}, nil
		default:
			return nil, ErrStale
		}
		if err != nil {
			return nil, err
		}
		var result Object
		err = a.mutate(func(_ *State, b *Board) error {
			var e error
			result, e = b.saveChat(p.Kind, p.Title, parsed, now)
			return e
		})
		return result, err
	case "sourcesRefresh":
		if !a.st.Live || a.st.Paused || a.busy["daily"] || a.busy["sourcesRefresh"] {
			return nil, errors.New("Refresh feeds in the active personal workspace after the current check.")
		}
		if len(b.Sources.Feeds) == 0 && p.Kind != "" {
			return nil, errors.New("Add a feed first.")
		}
		a.busy["sourcesRefresh"] = true
		a.changed()
		go func() {
			err := a.refreshSubscriptions(context.Background(), p.Kind, nil)
			if p.Kind == "" && err == nil {
				err = a.discoverSubscriptions(context.Background())
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			delete(a.busy, "sourcesRefresh")
			if err != nil {
				a.emit("notice", err.Error())
			}
			a.changed()
		}()
		return true, nil
	}
	return true, a.mutate(func(s *State, b *Board) error {
		switch method {
		case "sourcesReddit":
			if !s.Live {
				return ErrStale
			}
			if p.Clear {
				s.Settings.Reddit = sources.RedditAccess{}
				return nil
			}
			access := sources.RedditAccess{ClientID: strings.TrimSpace(p.ClientID), Username: strings.TrimPrefix(strings.TrimSpace(p.Name), "u/")}
			if !access.Valid() {
				return errors.New("Enter the installed app’s client ID and the Reddit username that registered it.")
			}
			s.Settings.Reddit = access
			return nil
		case "sourcesNote":
			return b.upsertNote(p, now)
		case "sourcesLink":
			return b.linkChat(p)
		case "sourcesSubscribe":
			if !s.Live {
				return errors.New("Use your personal workspace to subscribe.")
			}
			target, e := sources.FeedURL(p.Kind, p.URL)
			if e != nil {
				return e
			}
			log := &b.Sources
			for i, f := range log.Feeds {
				if target != f.URL {
					continue
				}
				if f.AutoSince == 0 {
					return errors.New("This feed is already saved.")
				}
				log.Feeds[i].AutoSince = 0
				log.Feeds[i].Useful = 0
				if title := clip(p.Title, 90); title != "" {
					log.Feeds[i].Title = title
				}
				return nil
			}
			if len(log.Feeds) >= maxSubscriptions && !b.retireSource(now, true) {
				return errors.New("Remove a subscription first. Circle supports up to 20 feeds.")
			}
			log.Discovery.Muted = slices.DeleteFunc(log.Discovery.Muted, func(u string) bool { return u == target })
			delete(log.Discovery.Retry, target)
			title := clip(p.Title, 90)
			if title == "" {
				title = p.Kind
			}
			b.Sources.Feeds = append(b.Sources.Feeds, sourceFeed{ID: id(), Title: title, Kind: p.Kind, URL: target})
			return nil
		case "sourcesUnmute":
			log := &b.Sources
			idx := slices.Index(log.Discovery.Muted, p.URL)
			if !s.Live || idx < 0 {
				return ErrStale
			}
			log.Discovery.Muted = slices.Delete(log.Discovery.Muted, idx, idx+1)
			delete(log.Discovery.Retry, p.URL)
			return nil
		case "sourcesKeep", "sourcesMute", "sourcesRemove":
			log := &b.Sources
			n := len(log.Feeds) + len(log.Notes) + len(log.Chats)
			if p.ID == "" {
				return ErrStale
			}
			for i, f := range log.Feeds {
				if f.ID != p.ID {
					continue
				}
				if method != "sourcesRemove" && (!s.Live || f.AutoSince == 0) {
					return ErrStale
				}
				if method == "sourcesKeep" {
					log.Feeds[i].AutoSince = 0
					log.Feeds[i].Useful = 0
					return nil
				}
				if (f.Kind == "YouTube" || f.Kind == "Substack") && !slices.Contains(log.Discovery.Muted, f.URL) {
					log.Discovery.Muted = append(log.Discovery.Muted, f.URL)
				}
				b.dropSubscription(f)
				return nil
			}
			if method != "sourcesRemove" {
				return ErrStale
			}
			log.Notes = slices.DeleteFunc(log.Notes, func(v sourceNote) bool { return v.ID == p.ID })
			log.Chats = slices.DeleteFunc(log.Chats, func(v sourceChat) bool { return v.ID == p.ID })
			if n == len(log.Feeds)+len(log.Notes)+len(log.Chats) {
				return ErrStale
			}
			return nil
		default:
			return ErrStale
		}
	})
}

func (a *Engine) refreshSources(ctx context.Context) error {
	return a.refreshSubscriptions(ctx, "", nil)
}

type readSubscription func(context.Context, string, string, time.Time) (string, []editor.Story, error)

// Subscribing should not poll every previous subscription. Automatic daily
// checks and an explicit Refresh feeds still fetch the full collection.
func (a *Engine) refreshSubscriptions(ctx context.Context, scope string, read readSubscription) error {
	a.mu.Lock()
	feeds := slices.Clone(a.st.Real.Sources.Feeds)
	reddit := &sources.RedditReader{Access: a.st.Settings.Reddit}
	chrome := roamBrowser{a, a.Hello.Installation, a.bridgeSession}
	useChrome := !reddit.Access.Valid() && a.roamChrome()
	gate := make(chan struct{}, 1)
	enabled := a.st.Live && !a.st.Paused
	now := a.now()
	if scope == "" {
		// Expired trials are retired during discovery. Do not fetch them again.
		feeds = slices.DeleteFunc(feeds, func(f sourceFeed) bool {
			f.measureUse(a.st.Real.Cards, now)
			return f.AutoSince != 0 && f.trialEnds() <= now.UnixMilli()
		})
	}
	a.mu.Unlock()
	switch scope {
	case "new":
		feeds = slices.DeleteFunc(feeds, func(f sourceFeed) bool { return f.At != 0 })
	case "Reddit":
		feeds = slices.DeleteFunc(feeds, func(f sourceFeed) bool { return f.Kind != "Reddit" })
	case "":
	default:
		return ErrStale
	}
	if !enabled || len(feeds) == 0 {
		return nil
	}
	useTrialReader := read == nil
	if read == nil {
		read = func(ctx context.Context, kind, raw string, now time.Time) (string, []editor.Story, error) {
			if kind == "Reddit" {
				if useChrome {
					select {
					case gate <- struct{}{}:
					case <-ctx.Done():
						return "", nil, ctx.Err()
					}
					defer func() { <-gate }()
					label := sources.PublicID("Reddit", raw)
					hits, e := chrome.Search(ctx, "subreddit:"+strings.TrimPrefix(label, "r/"), now)
					if e != nil {
						return "", nil, e
					}
					var list []editor.Story
					for _, h := range hits {
						if h.Community == label {
							list = append(list, h.Story)
						}
					}
					return label, list[:min(20, len(list))], nil
				}
				if !reddit.Access.Valid() {
					return "", nil, errors.New("Open Chrome with Circle Bridge " + bridge.TabVersion + " to read Reddit.")
				}
				return reddit.Read(ctx, raw, now)
			}
			return sources.Fetch(ctx, kind, raw, now)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	jobs := make(chan int, len(feeds))
	done := make(chan int, len(feeds))
	for i := range feeds {
		jobs <- i
	}
	close(jobs)
	for i := 0; i < min(len(feeds), 4); i++ {
		go func() {
			for idx := range jobs {
				f := &feeds[idx]
				reader := read
				if useTrialReader && f.AutoSince != 0 {
					reader = sources.FetchDiscovered
				}
				title, items, e := reader(ctx, f.Kind, f.URL, now)
				f.At = now.UnixMilli()
				if e != nil {
					f.Issue = e.Error()
					if f.Kind == "Reddit" {
						f.Items = nil
					}
				} else {
					if f.Title == f.Kind {
						f.Title = title
					}
					f.Items = items
					f.Issue = ""
				}
				done <- idx
			}
		}()
	}
	failed := 0
	for range feeds {
		if feeds[<-done].Issue != "" {
			failed++
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.st.Live || a.st.Paused {
		return nil
	}
	return a.mutate(func(_ *State, b *Board) error {
		for _, f := range feeds {
			if f.Kind == "Reddit" && reddit.Access != a.st.Settings.Reddit {
				continue
			}
			for j, old := range b.Sources.Feeds {
				if old.ID == f.ID && old.URL == f.URL && old.At <= f.At {
					old.measureUse(b.Cards, now)
					f.AutoSince, f.Useful = old.AutoSince, old.Useful
					if f.AutoSince == 0 && old.Title != "" && old.Title != old.Kind {
						f.Title = old.Title
					}
					b.Sources.Feeds[j] = f
				}
			}
		}
		b.News = slices.DeleteFunc(b.News, func(v editor.Story) bool {
			kind, _, found := strings.Cut(v.Source, " · ")
			return found && (kind == "Podcast" || kind == "YouTube" || kind == "Reddit" || kind == "Substack")
		})
		b.News = orderNews(mergeNews(mergeNews(b.News, b.sourceStories(now)), a.overnightStories()), b.publicTopics(now), now)
		b.log(now, "Subscriptions checked", fmt.Sprintf("%d feeds checked. %d unavailable.", len(feeds), failed), "")
		return nil
	})
}

// Community discussion entries have a short lifetime, including when
// automatic checks are paused. Discard the previous listing on failed reads.
func (b *Board) hasExpiredCommunityNews(now time.Time) bool {
	for _, f := range b.Sources.Feeds {
		if f.Kind == "Reddit" && slices.ContainsFunc(f.Items, func(v editor.Story) bool { return now.Sub(v.Published) > 48*time.Hour }) {
			return true
		}
	}
	return slices.ContainsFunc(b.News, func(v editor.Story) bool {
		return strings.HasPrefix(v.Source, "Reddit · ") && now.Sub(v.Published) > 48*time.Hour
	})
}
func (b *Board) dropExpiredCommunityNews(now time.Time) {
	for i, f := range b.Sources.Feeds {
		if f.Kind == "Reddit" {
			b.Sources.Feeds[i].Items = slices.DeleteFunc(f.Items, func(v editor.Story) bool { return now.Sub(v.Published) > 48*time.Hour })
		}
	}
	b.News = slices.DeleteFunc(b.News, func(v editor.Story) bool {
		return strings.HasPrefix(v.Source, "Reddit · ") && now.Sub(v.Published) > 48*time.Hour
	})
}

func (b *Board) demoSources(now time.Time) {
	b.Sources.Notes = []sourceNote{{id(), "The product demo test", "Take a product demo out of the conference room. Let a customer start from an empty screen and watch what happens.\n\nA question for the product team\nWhat step surprised you most?", now.Add(-2 * time.Hour).UnixMilli(), 1}}
	if len(b.People) > 0 {
		t := now.Add(-4 * time.Hour).UnixMilli()
		ch := sourceChat{ID: id(), Title: "Engineering roundtable", Channel: "Telegram", Owner: "You", Participants: []string{"You", b.People[0].Name}, At: t}
		ch.Items = []sources.Message{{ID: id(), Author: b.People[0].Name, Text: "Could we swap notes on accessibility testing next week?", At: t - 60000}, {ID: id(), Author: "You", Text: "Sure, I’ll send my checklist on Friday.", At: t}}
		ch.Links = map[string]string{b.People[0].Name: b.People[0].ID}
		b.Sources.Chats = []sourceChat{ch}
	}
}
