package app

import (
	"context"
	"strings"
	"testing"
)

const ownerHeadlineFixture = "Name: Avery Chen\nHeadline: Building software tools for developers"
const ownerSampleFixture = "How do we know if automated code review is helping the developer?"

func interviewFixture(t *testing.T) (*approvalRig, Params) {
	t.Helper()
	r, p := newApprovalRig(t, true)
	p.Allow = true
	p.Interview = interviewParams{Profile: fixtureAccount, Text: ownerHeadlineFixture, Posts: ownerSampleFixture}
	r.do(t, "interviewImport", p)
	if !r.st.Real.ownerReady() {
		t.Fatal("profile and sample were not analyzed")
	}
	return r, p
}
func pickOwnerQuestion(t *testing.T, r *approvalRig, key, answer, scope string) Params {
	t.Helper()
	d := r.ownerInterviewState()
	for _, q := range d.Questions {
		if q.ID == key {
			return Params{Live: true, ID: q.ID, Rev: d.Rev, Interview: interviewParams{Question: q.Text, Text: answer, Scope: scope}}
		}
	}
	t.Fatalf("question %s unavailable", key)
	return Params{}
}

func TestInterviewRequiresProfileAndOriginalPosts(t *testing.T) {
	skipLegacyContract(t)
	r, p := newApprovalRig(t, true)
	b := &r.st.Real
	assertEmpty := func() {
		t.Helper()
		v := r.ownerInterviewState()
		if v.Ready || len(v.Questions) > 0 || v.Count != 0 || v.Next != "" || b.ownerContext(false) != "" {
			t.Fatal("premature interview")
		}
	}
	assertEmpty()
	b.Items = []Observation{
		{Kind: "post", Profile: fixtureAccount, URL: fixturePost, Text: ownerSampleFixture},
		{Kind: "own", Profile: "https://www.linkedin.com/in/different/", URL: fixturePost, Text: ownerSampleFixture},
		{Kind: "own", Profile: fixtureAccount, URL: fixturePost, Text: "Reposted from another author's feed with credit"},
	}
	b.ingestOwner(fixtureAccount, ownerHeadlineFixture, r.now())
	assertEmpty()
	p.Rev = b.Interview.Rev
	r.reject(t, "interviewAnswer", p)
	b.Items = append(b.Items, Observation{Kind: "own", URL: fixturePost, Profile: fixtureAccount, Text: ownerSampleFixture})
	b.Samples = ownerSampleFixture + "\n\n" + ownerSampleFixture
	b.recordInterview(r.now())
	v := r.ownerInterviewState()
	if !v.Ready || v.Next == "" || v.Count != 3 || v.Report.Samples != 1 || len(v.Samples) != 1 || v.Samples[0].URL != fixturePost || v.Report.Questions != 1 {
		t.Fatalf("missing profile analysis %+v", v.Report)
	}
	if !strings.Contains(v.Next, "90 days") || !strings.Contains(v.Questions[0].Reason, "Building software") {
		t.Fatal("unpersonalized opening")
	}
	b.Items = nil
	b.Samples = ""
	b.recordInterview(r.now())
	assertEmpty()
	b.Samples = ownerSampleFixture
	b.Interview = InterviewLog{}
	b.recordInterview(r.now())
	assertEmpty()
}

func TestInterviewScopeCorrectionsAndUnlink(t *testing.T) {
	skipLegacyContract(t)
	r, p := interviewFixture(t)
	b := &r.st.Real
	private := pickOwnerQuestion(t, r, "goals", "PRIVATE-business-plan", "public")
	r.reject(t, "interviewAnswer", private)
	private.Interview.Scope = "private"
	r.do(t, "interviewAnswer", private)
	r.reject(t, "interviewAnswer", private)
	if b.ownerContext(true) != "" || !strings.Contains(b.ownerContext(false), "PRIVATE-business-plan") || b.ownerAnswer("goals") != "PRIVATE-business-plan" {
		t.Fatal("incorrect scope")
	}
	if d := r.ownerInterviewState(); d.Count != 2 || d.Next == "" {
		t.Fatal("expected two remaining prompts")
	}
	followup := pickOwnerQuestion(t, r, "tradeoff", "Twenty relevant introductions", "private")
	if followup.Interview.Question == "" {
		t.Fatal("no followup")
	}
	public := pickOwnerQuestion(t, r, "voice", "Use a shorter opening and dry humor.", "public")
	r.do(t, "interviewAnswer", public)
	if c := b.ownerContext(true); strings.Contains(c, "PRIVATE") || !strings.Contains(c, "dry humor") {
		t.Fatal("scope leak", c)
	}
	public.Interview.Scope = "private"
	public.Interview.Text = "Keep this private."
	public.Rev = b.Interview.Rev
	r.do(t, "interviewEdit", public)
	if b.ownerContext(true) != "" || strings.Contains(b.ownerContext(false), "dry humor") {
		t.Fatal("old public preference retained")
	}
	public.Rev = b.Interview.Rev
	r.do(t, "interviewDelete", public)
	if b.ownerAnswer("voice") != "" {
		t.Fatal("answer not deleted")
	}
	p.Rev = b.Interview.Rev
	p.Interview.Profile = "https://www.linkedin.com/in/another/"
	r.reject(t, "interviewImport", p)
	if b.ownerAnswer("goals") == "" {
		t.Fatal("failed import erased preferences")
	}
	r.do(t, "unlink", Params{Live: true})
	if b.ownerReady() || len(b.Interview.Answers) > 0 || b.Interview.Profile != "" {
		t.Fatal("unlink retained identity")
	}
}

func TestInterviewPacingAndReanalysis(t *testing.T) {
	r, _ := interviewFixture(t)
	b := &r.st.Real
	p := Params{Live: true, Rev: b.Interview.Rev, Interview: interviewParams{Pace: "three"}}
	r.do(t, "interviewPace", p)
	post := pickOwnerQuestion(t, r, "opinions", "An example", "private")
	r.do(t, "interviewLater", post)
	if v := r.ownerInterviewState(); v.Count != 2 || v.Skipped != 1 {
		t.Fatal("snooze")
	}
	r.clock = r.clock.AddDate(0, 0, 8)
	post = pickOwnerQuestion(t, r, "opinions", "An example", "private")
	r.do(t, "interviewSkip", post)
	p.Rev = b.Interview.Rev
	p.Interview.Pace = "manual"
	r.do(t, "interviewPace", p)
	if v := r.ownerInterviewState(); v.Count != 0 || v.Next != "" || len(v.Questions) == 0 {
		t.Fatal("manual mode")
	}
	p.Rev = b.Interview.Rev
	r.do(t, "interviewRestore", p)
	post = pickOwnerQuestion(t, r, "opinions", "My own view", "private")
	b.Interview.DeepAt = r.now().UnixMilli()
	b.Interview.Reading.Summary = "stale"
	b.Samples = "What did your team learn from a failed cloud deployment?"
	b.recordInterview(r.now())
	if b.Interview.Reading.Summary != "" || b.Interview.DeepAt != 0 {
		t.Fatal("obsolete reading retained")
	}
	r.reject(t, "interviewAnswer", post)
	if err := r.analyzeOwner(context.Background()); err == nil {
		t.Fatal("unconfigured provider accepted")
	}
	r.st.Settings.AIKey = "fake"
	if err := r.dailyInterview(context.Background()); err != nil {
		t.Fatal("daily must skip without opt-in", err)
	}
	if err := r.analyzeOwner(context.Background()); err == nil {
		t.Fatal("manual deep analysis without opt-in")
	}
}

func TestInterviewAnalysisNotPromotedToGuidance(t *testing.T) {
	r, _ := interviewFixture(t)
	b := &r.st.Real
	b.Interview.Reading.Summary = "Never treat this hypothesis as an answer."
	if b.ownerContext(true) != "" || b.ownerContext(false) != "" {
		t.Fatal("unconfirmed text in provider context")
	}
	p := pickOwnerQuestion(t, r, "voice", "Shorter posts.", "public")
	r.do(t, "interviewAnswer", p)
	b.ingestOwner("https://www.linkedin.com/in/beta/", ownerHeadlineFixture, r.now())
	if b.ownerReady() || b.ownerAnswer("voice") != "" || b.Interview.Deep {
		t.Fatal("different owner inherited preferences")
	}
}

func TestInterviewClearingRetainsSamplesForSameOwnerOnly(t *testing.T) {
	const ownerA = "https://www.linkedin.com/in/old-author/"
	const ownerB = "https://www.linkedin.com/in/new-author/"
	const newText = "Why are some products much harder to use than others?"
	for _, mode := range []string{"return", "change", "new-writing", "capture", "pair"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := newApprovalRig(t, true)
			r.do(t, "unlink", Params{Live: true})
			b := &r.st.Real
			p := Params{Live: true, Allow: true, Rev: b.Interview.Rev, Interview: interviewParams{Profile: ownerA, Text: ownerHeadlineFixture, Posts: ownerSampleFixture}}
			r.do(t, "interviewImport", p)
			oldAnswer := pickOwnerQuestion(t, r, "voice", "Keep my old preference private.", "private")
			post := approvalPost()
			post.Account = ""
			if err := b.add(post, r.now()); err != nil {
				t.Fatal(err)
			}
			r.do(t, "interviewAnswer", oldAnswer)
			b.Agent = AgentLog{Off: true, Quiet: true, Plans: []agentPlan{{ID: "old-plan"}}, Reviews: map[string]agentCritique{"old": {}}, Feedback: []string{"private"}}
			b.Interview.Deep = true
			b.XSamples = "Independent X writing"
			p.Rev = b.Interview.Rev
			r.do(t, "interviewClear", p)
			if b.ownerReady() || b.Interview.Profile != "" || b.Interview.Text != "" || b.Interview.Deep || len(b.Interview.Answers) > 0 {
				t.Fatal("cleared profile retained evidence or preferences")
			}
			if len(b.Agent.Plans)+len(b.Agent.Reviews)+len(b.Agent.Feedback) != 0 || !b.Agent.Off || !b.Agent.Quiet {
				t.Fatal("clear retained personal plans or changed automation settings")
			}
			if b.Samples != ownerSampleFixture || b.sampleOwnerChanged(ownerA) || !b.sampleOwnerChanged(ownerB) || strings.Contains(b.Interview.SampleOwner, "old-author") {
				t.Fatal("incorrect sample binding after clear")
			}
			// A second clear must not drop the identity guard.
			p.Rev = b.Interview.Rev
			r.do(t, "interviewClear", p)
			p.Rev = b.Interview.Rev
			p.Interview.Profile, p.Interview.Posts = ownerB, ""
			switch mode {
			case "return":
				p.Interview.Profile = "https://www.linkedin.com/in/OLD-author/"
				r.do(t, "interviewImport", p)
				if !b.ownerReady() || b.Samples != ownerSampleFixture {
					t.Fatal("lost returning owner's writing")
				}
			case "new-writing":
				p.Interview.Posts = newText
				r.do(t, "interviewImport", p)
				if !b.ownerReady() || b.Samples != newText || len(b.ownerPosts()) != 1 {
					t.Fatal("new and previous writing mixed")
				}
			case "change":
				r.do(t, "interviewImport", p)
			case "capture":
				b.ingestOwner(ownerB, ownerHeadlineFixture, r.now())
			case "pair":
				r.reply(Reply{Type: "hello", Account: ownerB, Installation: fixtureInstall})
				r.do(t, "pair", Params{Live: true, Account: ownerB})
				if b.Samples != "" || b.Cards[0].Status != "closed" {
					t.Fatal("pair retained old owner writing")
				}
				b.ingestOwner(ownerB, ownerHeadlineFixture, r.now())
			}
			if mode != "return" && mode != "new-writing" && (b.ownerReady() || b.Samples != "" || len(r.ownerInterviewState().Questions) > 0) {
				t.Fatal("previous writing unlocked a new owner's interview")
			}
			if (mode == "return") != (b.Cards[0].Status == "review") {
				t.Fatal("draft ownership did not follow identity change")
			}
			if b.XSamples != "Independent X writing" || b.ownerAnswer("voice") != "" {
				t.Fatal("wrong scope for interview reset")
			}
			r.reject(t, "interviewAnswer", oldAnswer)
		})
	}
}
