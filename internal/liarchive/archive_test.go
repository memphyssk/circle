package liarchive

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func dataZIP(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for k, v := range entries {
		f, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write([]byte(v)); e != nil {
			t.Fatal(e)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func input(t *testing.T, name string, data []byte) Archive {
	t.Helper()
	a, e := Parse(name, bytes.NewReader(data), int64(len(data)))
	if e != nil {
		t.Fatal(e)
	}
	return a
}

const contacts = "\uFEFFNotes:\r\nNotes and permissions, go here.\r\n\r\nFirst Name,Last Name,URL,Email Address,Company,Position,Connected On,Notes\r\n" +
	"Zoë,李,https://fr.linkedin.com/in/Zo%C3%AB?tracking=1,zoe@example.org,\"Alpha, Beta\",\"Chief \"\"Product\"\" Officer\",07 Jan 2025,\"New\r\ncontact\"\r\n" +
	"Alex,Kim,http://www.linkedin.com/in/alex-kim/,,,,8 Feb 2025,\r\n" +
	"Alex,Kim,https://badlinkedin.com/in/wrong/,not-an-email,,,,\r\n" +
	",,,,,,,\r\n"

func TestConnectionsAndFormats(t *testing.T) {
	a := input(t, "Renamed download.csv", []byte(contacts))
	if len(a.Connections) != 3 || a.Skipped != 1 || len(a.Files) != 1 || len(a.Warnings) < 2 {
		t.Fatal(a)
	}
	c := a.Connections[0]
	if c.Name != "Zoë 李" || c.Company != "Alpha, Beta" || c.Position != "Chief \"Product\" Officer" || c.Notes != "New\ncontact" || c.Email != "zoe@example.org" || c.At != time.Date(2025, 1, 7, 0, 0, 0, 0, time.Local).UnixMilli() || c.Profile != "https://www.linkedin.com/in/Zo%C3%AB/" {
		t.Fatal(c)
	}
	if a.Connections[1].Profile != "https://www.linkedin.com/in/alex-kim/" || a.Connections[2].Profile != "" || a.Connections[2].Email != "" {
		t.Fatal(a.Connections)
	}
	for _, bo := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		var b bytes.Buffer
		s := "\uFEFFFirst Name;Last Name;URL;Connected On\rАня;Y. 🦉;https://www.linkedin.com/in/anya;05 Dec 2025\r"
		binary.Write(&b, bo, utf16.Encode([]rune(s)))
		a := input(t, "Connections.csv", b.Bytes())
		if len(a.Connections) != 1 || a.Connections[0].Name != "Аня Y. 🦉" {
			t.Fatal(a)
		}
	}
	a = input(t, "Connections.csv", []byte("First Name\tLast Name\tConnected On\nRen\xe9\tO\x92Brien\t1 May 2024\n"))
	if len(a.Connections) != 1 || a.Connections[0].Name != "René O’Brien" || len(a.Warnings) != 1 {
		t.Fatal(a)
	}
}

func TestArchiveAndPrivacy(t *testing.T) {
	data := dataZIP(t, map[string]string{
		"folder/Connections.csv": contacts,
		"folder/Shares.csv":      "Date,ShareLink,ShareCommentary,SharedUrl,MediaUrl,Visibility\n2026-04-02 09:20:02 UTC,https://www.linkedin.com/feed/update/urn%3Ali%3Aactivity%3A987654/?trackingId=secret,Post,https://other.example.com,,CONNECTIONS\n",
		"folder/Comments.csv":    "Date,Link,Message\n2025-05-06,https://www.linkedin.com/feed/update/urn:li:activity:123456/,Response\n",
		"folder/Reactions.csv":   "Date,Type,Link\n2025-05-06,LIKE,https://www.linkedin.com/feed/update/urn:li:activity:123456/\n",
		"folder/messages.csv": "CONVERSATION ID,CONVERSATION TITLE,FROM,SENDER PROFILE URL,TO,RECIPIENT PROFILE URLS,DATE,SUBJECT,CONTENT,FOLDER,IS MESSAGE DRAFT\n" +
			"1,,Alex,https://www.linkedin.com/in/alex-kim,Me,https://www.linkedin.com/in/me/,2025-02-01 15:32:10 UTC,,Hello,INBOX,No\n" +
			"2,,Me,https://www.linkedin.com/in/me/,\"Alex, Bob\",,2025-02-01 15:42:10 UTC,,Hi all,SENT,No\n" +
			"3,,Me,,Alex,,2025-03-03,,Unsent,DRAFTS,Yes\n",
		"folder/Invitations.csv":   "From,To,Sent At,Message,Direction,inviterProfileUrl,inviteeProfileUrl\nAlex,Me,2025-01-02,,INCOMING,https://linkedin.com/in/alex-kim,https://linkedin.com/in/me\n",
		"Profile.csv":              "First Name,Last Name,Address,Headline,Summary,Geo Location,Industry\nA,B,Private address,Founder,Summary,Germany,Tech\n",
		"Positions.csv":            "Company Name,Title,Description,Started On,Finished On\nDemo,Owner,Description,2018,2024\n",
		"Skills.csv":               "Name\nWriting\nDesign\n",
		"Email Addresses.csv":      "Email Address,Primary\nsecond@example.com,No\nmain@example.com,Yes\n",
		"SearchQueries.csv":        "first name,last name\nShould,Skip\n",
		"__MACOSX/Connections.csv": contacts,
	})
	path := filepath.Join(t.TempDir(), "private test.zip")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Files) != 10 || len(a.Activities) != 6 || len(a.Connections) != 3 || a.Profile.Email != "main@example.com" || a.Profile.Location != "Germany" || len(a.Profile.Positions) != 1 || len(a.Profile.Skills) != 2 {
		t.Fatal(a)
	}
	seen := map[string]bool{}
	for _, v := range a.Activities {
		if v.ID == "" || seen[v.ID] || v.At == 0 {
			t.Fatal(v)
		}
		seen[v.ID] = true
		switch v.Kind {
		case "post":
			if v.Visibility != "CONNECTIONS" || v.Text != "Post" || v.URL != "https://www.linkedin.com/feed/update/urn:li:activity:987654/" {
				t.Fatal(v)
			}
		case "message":
			if v.Group != (v.Conversation == "2") || v.Text == "Unsent" {
				t.Fatal(v)
			}
		case "invitation":
			if v.Direction != "incoming" || v.FromProfile != "https://www.linkedin.com/in/alex-kim/" {
				t.Fatal(v)
			}
		}
	}
}
func TestReject(t *testing.T) {
	for _, bad := range []string{"https://linkedin.com.evil.test/in/j", "https://foo@linkedin.com/in/name", "https://linkedin.com/in/%2F", "https://linkedin.com/in/..", "https://linkedin.com/in/x/edit", "javascript:doSomething()"} {
		if profileURL(bad) != "" {
			t.Fatal(bad)
		}
	}
	for _, data := range [][]byte{[]byte("not a zip"), dataZIP(t, map[string]string{"../Connections.csv": contacts}), dataZIP(t, map[string]string{"Connections.csv": contacts, "folder/CONNECTIONS.csv": contacts}), dataZIP(t, map[string]string{"Connections.csv": contacts + "x,\"" + strings.Repeat("x", maxRecord+1)})} {
		a, e := Parse("secret.zip", bytes.NewReader(data), int64(len(data)))
		if e == nil || len(a.Connections) > 0 || strings.Contains(e.Error(), "secret") {
			t.Fatal(a, e)
		}
	}
}
func TestGroups(t *testing.T) {
	me, peer := "https://www.linkedin.com/in/me/", "https://www.linkedin.com/in/ada/"
	a := Archive{Activities: []Activity{
		{Kind: "invitation", Direction: "incoming", ToProfile: me},
		{Kind: "message", FromProfile: peer, ToProfile: me},
		{Kind: "message", FromProfile: me, ToProfile: peer},
		{Kind: "message", FromProfile: peer, ToProfile: me, Conversation: "group"},
		{Kind: "message", FromProfile: "https://www.linkedin.com/in/another/", ToProfile: me, Conversation: "group"},
	}}
	a.markGroups()
	if a.Activities[1].Group || a.Activities[2].Group || !a.Activities[3].Group || !a.Activities[4].Group {
		t.Fatal(a)
	}
}
