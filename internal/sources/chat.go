// Package sources reads explicitly selected exports and public subscriptions.
// Imported private material is never added to the public story list.
package sources

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Message struct {
	ID, Author, Text string
	At               int64
}

const (
	MaxUpload   = 24 << 20
	MaxMessages = 2000
	MaxNote     = 100000
)

type Chat struct {
	ID, Name string
	Messages []Message
	Skipped  int
}

func Key(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}
func brief(s string, max int) string {
	v := strings.TrimSpace(s)
	if len(v) <= max {
		return v
	}
	r := []rune(v)
	return string(r[:min(len(r), max)])
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' || unicode.Is(unicode.Cf, r) && r != 0x200d {
			return -1
		}
		return r
	}, s)
}
func clock(raw string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, "Mon, 2 Jan 2006 15:04:05 -0700", "2006-01-02"} {
		if t, e := time.ParseInLocation(layout, strings.TrimSpace(raw), time.Local); e == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("Unsupported date")
}
func (c *Chat) appendMessage(id, author, body string, at int64) {
	author = brief(clean(author), 140)
	body = brief(clean(body), 3200)
	if at <= 0 || author == "" || body == "" {
		c.Skipped++
		return
	}
	if id == "" {
		id = fmt.Sprintf("%d\n%s\n%s", at, author, body)
	}
	c.Messages = append(c.Messages, Message{Key(id), author, body, at})
}

func Telegram(data []byte) (Chat, error) {
	var root struct {
		Name     string      `json:"name"`
		ID       json.Number `json:"id"`
		Messages []struct {
			ID               json.Number `json:"id"`
			From, Type, Date string
			Sender           string      `json:"from_id"`
			Unix             json.Number `json:"date_unixtime"`
			Text             json.RawMessage
		} `json:"messages"`
	}
	var c Chat
	if len(data) > MaxUpload || !utf8.Valid(data) || json.Unmarshal(bytes.TrimPrefix(data, []byte("\uFEFF")), &root) != nil || len(root.Messages) == 0 {
		return c, errors.New("Select the result.json export from one Telegram chat. Whole-account exports are unsupported.")
	}
	c.ID, c.Name = root.ID.String(), brief(clean(root.Name), 120)
	for _, m := range root.Messages {
		if m.Type != "message" || m.From == "" || len(m.Text) == 0 {
			c.Skipped++
			continue
		}
		at, _ := m.Unix.Int64()
		if at <= 0 {
			if t, e := clock(m.Date); e == nil {
				at = t.Unix()
			}
		}
		if at <= 0 || at > 32503680000 {
			c.Skipped++
			continue
		}
		var body string
		if json.Unmarshal(m.Text, &body) != nil {
			var parts []json.RawMessage
			if json.Unmarshal(m.Text, &parts) != nil {
				c.Skipped++
				continue
			}
			var joined strings.Builder
			for _, part := range parts {
				var s string
				if json.Unmarshal(part, &s) != nil {
					var p struct{ Text string }
					if json.Unmarshal(part, &p) == nil {
						s = p.Text
					}
				}
				joined.WriteString(s)
			}
			body = joined.String()
		}
		author := m.From
		if m.Sender != "" {
			author = brief(author, 90) + " · " + brief(m.Sender, 44)
		}
		c.appendMessage(m.ID.String(), author, body, at*1000)
	}
	return c, c.check()
}

func (c *Chat) check() error {
	if len(c.Messages) == 0 {
		return errors.New("No dated text messages were recognized. Check the export and date order.")
	}
	return nil
}

var stamp = regexp.MustCompile(`^\[?(\d{1,4})[./-](\d{1,2})[./-](\d{1,4})[, ]+([0-9]{1,2}):(\d{2})(?::(\d{2}))? *(?i:([ap]m))?\]? *(?:- )?(.*)$`)
var sender = regexp.MustCompile(`^([^:\n]{1,140}): (.*)$`)

func WhatsApp(data []byte, order string) (Chat, error) {
	var c Chat
	if len(data) > MaxUpload || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return c, errors.New("Use a UTF-8 WhatsApp text export up to 24 MB.")
	}
	if order != "dmy" && order != "mdy" {
		return c, errors.New("Choose day-first or month-first dates.")
	}
	var body strings.Builder
	var author string
	var at int64
	flush := func() {
		if author != "" {
			text := strings.TrimSpace(body.String())
			switch strings.ToLower(text) {
			case "<media omitted>", "image omitted", "video omitted", "sticker omitted", "audio omitted", "document omitted", "contact card omitted", "this message was deleted", "you deleted this message":
				c.Skipped++
			default:
				c.appendMessage("", author, text, at)
			}
		}
		body.Reset()
		author = ""
		at = 0
	}
	spaces := strings.NewReplacer("\u202f", " ", "\u00a0", " ")
	for len(data) > 0 {
		var raw []byte
		raw, data, _ = bytes.Cut(data, []byte("\n"))
		line := strings.TrimSpace(spaces.Replace(clean(string(raw))))
		row := stamp.FindStringSubmatch(line)
		if row == nil {
			if author != "" && body.Len() < 12800 {
				body.WriteByte('\n')
				body.WriteString(line)
			}
			continue
		}
		flush()
		parts := sender.FindStringSubmatch(row[8])
		if parts == nil {
			c.Skipped++
			continue
		}
		num := func(i int) int { n, _ := strconv.Atoi(row[i]); return n }
		d, m, y, h := num(1), num(2), num(3), num(4)
		if len(row[1]) == 4 {
			y, d = d, y
		} else if order == "mdy" {
			d, m = m, d
		}
		if y < 100 {
			y += 2000
		}
		if row[7] != "" {
			if h < 1 || h > 12 {
				c.Skipped++
				continue
			}
			h %= 12
			if strings.EqualFold(row[7], "PM") {
				h += 12
			}
		}
		t := time.Date(y, time.Month(m), d, h, num(5), num(6), 0, time.Local)
		if t.Day() != d || int(t.Month()) != m || t.Year() != y || t.Hour() != h || num(5) > 59 || num(6) > 59 || y < 2000 {
			c.Skipped++
			continue
		}
		author = parts[1]
		at = t.UnixMilli()
		body.WriteString(parts[2])
	}
	flush()
	return c, c.check()
}

// Retain the newest bounded slice. An edited Telegram message replaces the
// old text for that message ID. A repeated WhatsApp export is idempotent.
func Merge(old, fresh []Message) ([]Message, int) {
	seen := map[string]Message{}
	for _, m := range old {
		seen[m.ID] = m
	}
	n := 0
	for _, m := range fresh {
		if before, ok := seen[m.ID]; !ok || before != m {
			n++
		}
		seen[m.ID] = m
	}
	out := make([]Message, 0, len(seen))
	for _, m := range seen {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At == out[j].At {
			return out[i].ID < out[j].ID
		}
		return out[i].At > out[j].At
	})
	size := 0
	for i, m := range out {
		size += len(m.Text) + len(m.Author) + 80
		if i >= MaxMessages || size > 1200<<10 {
			return out[:i:i], n
		}
	}
	return out, n
}
