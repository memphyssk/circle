package liarchive

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Identifiers must never be truncated to match an unrelated profile. Preserve
// non-Latin slugs by percent-encoding exactly one validated path component.
func linkedin(raw string) *url.URL {
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, "\r\n\t \\") {
		return nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host != u.Hostname() || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	h := strings.ToLower(u.Host)
	if h != "linkedin.com" && !strings.HasSuffix(h, ".linkedin.com") {
		return nil
	}
	return u
}
func profileURL(raw string) string {
	u := linkedin(raw)
	if u == nil || !strings.HasPrefix(u.Path, "/in/") {
		return ""
	}
	slug := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/in/"), "/")
	if slug == "" || slug == "." || slug == ".." || len(slug) > 512 || !utf8.ValidString(slug) {
		return ""
	}
	for _, r := range slug {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && !strings.ContainsRune("-_.~", r) {
			return ""
		}
	}
	return "https://www.linkedin.com/in/" + url.PathEscape(slug) + "/"
}

var activityPath = regexp.MustCompile(`^/feed/update/urn:li:(activity|share|ugcPost):[0-9]{6,24}/?$`)
var postPath = regexp.MustCompile(`^/posts/[a-zA-Z0-9._~-]+/?$`)

func postURL(raw string) string {
	u := linkedin(raw)
	if u == nil || (!activityPath.MatchString(u.Path) && !postPath.MatchString(u.Path)) {
		return ""
	}
	return "https://www.linkedin.com" + strings.TrimSuffix(u.Path, "/") + "/"
}
func email(raw string) string {
	if len(raw) > 320 || strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw {
		return ""
	}
	return strings.Clone(raw)
}
func timestamp(raw string) int64 {
	if len(raw) > 96 {
		return 0
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700", "2006-01-02 15:04:05 -07:00", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02", "2 Jan 2006", "2 January 2006", "Jan 2, 2006", "January 2, 2006", "1/2/2006", "2.1.2006"} {
		if t, e := time.ParseInLocation(f, raw, time.Local); e == nil && t.Year() >= 2002 && t.Year() < 2200 {
			return t.UnixMilli()
		}
	}
	return 0
}
func (a *Archive) text(raw string, max int) string {
	if len(raw) > max && utf8.RuneCountInString(raw) > max {
		raw = string([]rune(raw)[:max])
		a.warn("Some unusually long text was shortened.")
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' || unicode.Is(unicode.Cf, r) && r != 0x200d && r != 0x200c {
			return -1
		}
		return r
	}, strings.Clone(raw)))
}
func (a *Archive) connection(r row) Connection {
	c := Connection{
		FirstName: a.text(r.get("firstname", "givenname", "prénom", "vorname", "nombre", "имя"), 256),
		LastName:  a.text(r.get("lastname", "familyname", "surname", "nom", "nachname", "apellidos", "apellido", "фамилия"), 256),
		Company:   a.text(r.get("company", "companyname", "currentcompany", "entreprise", "unternehmen", "empresa", "компания"), 512),
		Position:  a.text(r.get("position", "jobtitle", "title", "currentposition", "poste", "puesto", "cargo", "должность"), 512),
		Notes:     a.text(r.get("notes", "note"), 6000),
		Date:      a.text(r.get("connectedon", "connectiondate", "dateconnected", "connectéle", "vernetztam", "encontactodesde", "датаустановленияконтакта"), 96),
	}
	raw := r.get("url", "profileurl", "linkedinurl", "publicprofileurl", "linkedinprofileurl", "profilelink", "profilurl", "ссылканапрофиль")
	c.Profile = profileURL(raw)
	if raw != "" && c.Profile == "" {
		a.warn("Some profile URLs could not be verified and were left blank.")
	}
	raw = r.get("emailaddress", "email", "emailaddresses", "adresseemail", "adresseelectronique", "adressemail", "emailadresse", "direccióndecorreoelectrónico", "адресэлектроннойпочты")
	c.Email = email(raw)
	if raw != "" && c.Email == "" {
		a.warn("Some email addresses were invalid and were left blank.")
	}
	c.Name = strings.TrimSpace(c.FirstName + " " + c.LastName)
	if c.Name == "" {
		c.Name = a.text(r.get("fullname", "name"), 512)
	}
	c.At = timestamp(c.Date)
	return c
}
func direction(s string) string {
	switch strings.ToLower(s) {
	case "incoming", "inbound", "received", "in":
		return "incoming"
	case "outgoing", "outbound", "sent", "out":
		return "outgoing"
	}
	return ""
}
func (a *Archive) activity(file string, r row) bool {
	v := Activity{
		Date:      a.text(r.get("date", "createdat", "sentat", "timestamp", "sentdate"), 96),
		Direction: direction(r.get("direction", "invitertype")),
	}
	v.At = timestamp(v.Date)
	switch file {
	case "Shares.csv":
		v.Kind = "post"
		v.Text = a.text(r.get("sharecommentary", "postcontent", "commentary", "content", "text"), 16000)
		v.Visibility = a.text(r.get("visibility", "audience"), 90)
		v.URL = postURL(r.get("sharelink", "link", "url", "posturl"))
	case "Comments.csv":
		v.Kind = "comment"
		v.Text = a.text(r.get("message", "comment", "commentary", "text"), 6000)
		v.URL = postURL(r.get("link", "url", "posturl"))
	case "Reactions.csv":
		v.Kind = "reaction"
		v.Text = a.text(r.get("type", "reaction", "reactiontype"), 96)
		v.URL = postURL(r.get("link", "url", "posturl"))
	case "messages.csv", "Invitations.csv":
		if file == "messages.csv" {
			draft := strings.ToLower(r.get("ismessagedraft", "isdraft"))
			if draft == "yes" || draft == "true" || draft == "1" || strings.EqualFold(r.get("folder"), "drafts") {
				return false
			}
		}
		v.Kind = "message"
		if file == "Invitations.csv" {
			v.Kind = "invitation"
		}
		v.From = a.text(r.get("from", "sender", "inviter"), 512)
		v.To = a.text(r.get("to", "recipient", "invitee"), 512)
		v.FromProfile = profileURL(r.get("senderprofileurl", "inviterprofileurl", "fromprofileurl", "senderurl"))
		recipients := r.get("recipientprofileurls", "recipientprofileurl", "inviteeprofileurl", "toprofileurl", "recipienturl")
		v.Group = strings.ContainsAny(v.To+recipients, ",;|\n") || strings.Count(recipients, "linkedin.com/in/") > 1
		if !v.Group {
			v.ToProfile = profileURL(recipients)
		}
		v.Text = a.text(r.get("content", "message", "text", "body"), 8000)
		v.Conversation = a.text(r.get("conversationid", "threadid"), 512)
	default:
		return false
	}
	if v.Text == "" && v.URL == "" && v.From == "" && v.To == "" && v.FromProfile == "" && v.ToProfile == "" {
		return false
	}
	// Stable across filename changes and re-exports. Identical exported records
	// share one ID. In particular, recipients participate in the hash.
	raw := strings.Join([]string{v.Kind, v.Date, v.URL, v.From, v.To, v.FromProfile, v.ToProfile, v.Conversation, v.Text}, "\x00")
	sum := sha256.Sum256([]byte(raw))
	v.ID = hex.EncodeToString(sum[:16])
	a.Activities = append(a.Activities, v)
	return true
}
func (a *Archive) add(file string, r row) bool {
	p := &a.Profile
	switch file {
	case "Connections.csv":
		c := a.connection(r)
		if c.Name == "" && c.Profile == "" && c.Email == "" {
			return false
		}
		a.Connections = append(a.Connections, c)
	case "Profile.csv":
		if p.Name != "" {
			return false
		}
		c := a.connection(r)
		p.Name = c.Name
		p.URL = c.Profile
		if c.Email != "" && p.Email == "" {
			p.Email = c.Email
		}
		p.Headline = a.text(r.get("headline", "title"), 512)
		p.Summary = a.text(r.get("summary", "about"), 8000)
		p.Location = a.text(r.get("geolocation", "location", "city", "countrycode"), 512)
		p.Industry = a.text(r.get("industry"), 512)
	case "Positions.csv":
		pos := Position{Company: a.text(r.get("companyname", "company"), 512), Title: a.text(r.get("title", "position"), 512), Start: a.text(r.get("startedon", "startdate", "start"), 96), End: a.text(r.get("finishedon", "enddate", "end"), 96), Description: a.text(r.get("description", "summary"), 6000)}
		if pos.Company == "" && pos.Title == "" {
			return false
		}
		p.Positions = append(p.Positions, pos)
	case "Skills.csv":
		skill := a.text(r.get("name", "skill", "skillname"), 256)
		if skill == "" {
			return false
		}
		p.Skills = append(p.Skills, skill)
	case "Email Addresses.csv":
		addr := email(r.get("emailaddress", "email"))
		if addr == "" {
			return false
		}
		primary := strings.ToLower(r.get("primary", "isprimary"))
		if p.Email == "" || primary == "true" || primary == "yes" || primary == "1" {
			p.Email = addr
		}
	default:
		return a.activity(file, r)
	}
	return true
}

// A group conversation can have apparently direct messages. Keep the group
// flag on every row if any row names multiple recipients, or if the same
// conversation has more than two distinct participant profiles.
func (a *Archive) markGroups() {
	type thread struct {
		one, two string
		group    bool
	}
	threads := map[string]thread{}
	for _, v := range a.Activities {
		if v.Kind != "message" || v.Conversation == "" {
			continue
		}
		t := threads[v.Conversation]
		t.group = t.group || v.Group
		for _, p := range []string{v.FromProfile, v.ToProfile} {
			if p == "" || p == t.one || p == t.two {
				continue
			}
			switch {
			case t.one == "":
				t.one = p
			case t.two == "":
				t.two = p
			default:
				t.group = true
			}
		}
		threads[v.Conversation] = t
	}
	for n, v := range a.Activities {
		if v.Kind == "message" && threads[v.Conversation].group {
			a.Activities[n].Group = true
		}
	}
}
