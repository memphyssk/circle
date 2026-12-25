package app

import (
	"archive/zip"
	"github.com/local/circle/internal/liarchive"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func importFixture(t *testing.T, now time.Time) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "LinkedIn Export.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	stamp := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	for name, text := range map[string]string{
		"Connections.csv": "Notes:\nMore details below.\n\nFirst Name,Last Name,URL,Email Address,Company,Position,Connected On\nAda,Lovelace,https://www.linkedin.com/in/ada/,ada@example.org,Engines,Founder,2 Jan 2020\nAda,Lovelace,https://www.linkedin.com/in/ada-2/,,Startup,President,3 Jan 2021\nCasey,Smith,,,,,3 Jan 2020\n",
		"Shares.csv":      "Date,ShareLink,ShareCommentary,Visibility\n" + stamp + ",https://www.linkedin.com/feed/update/urn:li:activity:3456789/,A public writing example about how we build technology.,PUBLIC\n" + stamp + ",https://www.linkedin.com/feed/update/urn:li:activity:3456790/,Sensitive draft for limited audience.,CONNECTIONS_ONLY\n",
		"Profile.csv":     "First Name,Last Name,URL,Headline,Industry\nExample,Owner," + fixtureAccount + ",Analyst,Software\n",
		"Comments.csv":    "Date,Link,Message\n" + stamp + ",https://www.linkedin.com/feed/update/urn:li:activity:1234509876/,Nice paper\n",
		"messages.csv":    "CONVERSATION ID,FROM,SENDER PROFILE URL,TO,RECIPIENT PROFILE URLS,DATE,CONTENT\n1,Ada,https://www.linkedin.com/in/ada/,Owner," + fixtureAccount + "," + stamp + ",Private reminder\n2,Owner," + fixtureAccount + ",Ada,https://www.linkedin.com/in/ada/," + stamp + ",I will send the slide deck.\n3,Ada,https://www.linkedin.com/in/ada/,Everybody,\"" + fixtureAccount + ",https://www.linkedin.com/in/other/\"," + stamp + ",Group reminder\n",
	} {
		w, err := z.Create("export/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if z.Close() != nil || f.Close() != nil {
		t.Fatal("archive close")
	}
	return path
}

func TestArchiveSelectionAndReimport(t *testing.T) {
	r, _ := newApprovalRig(t, true)
	path := importFixture(t, r.clock)
	preview := func() string {
		v, err := r.Handle("archivePreview", Params{Live: true, Data: path})
		if err != nil {
			t.Fatal(err)
		}
		return v.(Object)["ID"].(string)
	}
	first := preview()
	if len(r.st.Real.People) != 0 || len(r.st.Real.Archive.Events) > 0 {
		t.Fatal("preview wrote data")
	}
	r.do(t, "archiveCancel", Params{Live: true, ID: first})
	r.reject(t, "archiveCommit", Params{Live: true, ID: first, Text: "connections"})
	token := preview()
	r.do(t, "archiveCommit", Params{Live: true, ID: token, Text: "connections"})
	r.reject(t, "archiveCommit", Params{Live: true, ID: token, Text: "post"})
	b := &r.st.Real
	if len(b.People) != 3 || b.Samples != "" || len(b.Archive.Messages) > 0 || len(b.Archive.Events) > 0 || b.People[0].Star {
		t.Fatal("selection not honored")
	}
	person := b.People[0]
	person.Name = "Edited Name"
	r.do(t, "person", Params{Live: true, ID: person.ID, Name: person.Name, Profile: person.Profile, Email: person.Email, Note: "Manual note"})
	r.do(t, "star", Params{Live: true, ID: person.ID})
	var samples string
	for i := 0; i < 2; i++ {
		r.do(t, "archiveCommit", Params{Live: true, ID: preview(), Text: "connections,message,post,profile,comment"})
		b = &r.st.Real
		if len(b.People) != 3 || len(b.Archive.Messages) != 2 || len(b.Archive.Events) != 3 || !b.People[0].Star || b.People[0].Name != "Edited Name" || b.People[0].Note != "Manual note" {
			t.Fatalf("unexpected import %+v people=%+v messages=%+v events=%+v", b.Archive.Last, b.People, b.Archive.Messages, b.Archive.Events)
		}
		if !strings.Contains(b.Samples, "public writing") || strings.Contains(b.Samples, "Sensitive") || strings.Contains(b.Samples, "reminder") || !strings.Contains(b.archiveStyle(), "Analyst") {
			t.Fatal("privacy boundary or voice sample failure")
		}
		if i == 1 && (samples != b.Samples || b.Archive.Last.New != 0 || b.Archive.Last.Activities != 0) {
			t.Fatal("duplicate import")
		}
		samples = b.Samples
	}
	if len(b.relationEvents(r.clock)[person.ID]) != 2 {
		t.Fatal("timeline missing")
	}
	if len(r.frames) > 0 || len(b.Cards) > 0 {
		t.Fatal("import caused action")
	}
	v, err := r.Handle("archiveSearch", Params{Live: true, Text: "Sensitive"})
	if err != nil || v.(Object)["Total"] != 1 {
		t.Fatal("archive search failed")
	}
	r.reject(t, "archiveSample", Params{Live: true, ID: v.(Object)["Events"].([]exportEvent)[0].ID})
	token = preview()
	r.clock = r.clock.Add(16 * time.Minute)
	r.reject(t, "archiveCommit", Params{Live: true, ID: token, Text: "connections"})
}
func TestArchiveIdentityConflicts(t *testing.T) {
	b := Board{People: []Person{{ID: "a", Name: "Unrelated", Email: "a@example.com", Star: true}, {ID: "b", Profile: "https://www.linkedin.com/in/b/", Muted: true}}}
	rows := []liarchive.Connection{
		{Name: "Unrelated", Email: "A@example.com", Profile: "https://www.linkedin.com/in/B/"},
		{Name: "Unrelated", Email: "B@example.com", Profile: "https://www.linkedin.com/in/c/"},
		{Name: "Ada", Email: "a@example.com", Profile: "https://www.linkedin.com/in/a/"},
		{Name: "Unrelated", Profile: "https://www.linkedin.com/in/B/"},
	}
	p := mergeExport(&b, rows, fixtureAccount)
	if p.Conflicts != 1 || p.New != 1 || p.Existing != 2 || !p.People[0].Star || !p.People[1].Muted || p.People[0].Profile != rows[2].Profile || p.People[1].Email != "" {
		t.Fatal(p)
	}
	if b.People[0].Profile != "" {
		t.Fatal("preview changed identities")
	}
}
