package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/local/circle/internal/editor"
)

// The interview is scoped to one LinkedIn identity on one board. It is
// deliberately separate from the connection graph and publishing ledger.
type InterviewLog struct {
	Automatic                     bool
	Profile, Text, Name, Headline string
	Imported, Deep                bool
	Captured, Analyzed, DeepAt    int64
	Fingerprint, SampleOwner      string
	Report                        ownerReport
	Reading                       editor.OwnerReading
	Answers                       map[string]ownerAnswer
	Deferred                      map[string]int64
	Rev                           int
	Pace, LastDay                 string
	Today                         int
}
type ownerReport struct {
	Samples, Questions, Words int
	Subjects                  []string
	Summary, ProfileFocus     string
}
type ownerAnswer struct {
	ID, Field, Label, Question, Text, Scope string
	PublicAllowed                           bool
	At                                      int64
}
type interviewParams struct {
	Profile, Text, Posts, Scope, Pace, Question string
}
type ownerQuestion struct {
	ID, Field, Label, Kind, Text, Reason, Example, Link string
	Choices                                             []string
	PublicAllowed                                       bool
	Score                                               int
}
type ownerPost struct{ Text, URL string }
type interviewState struct {
	XDetail                                                   string
	Automatic, XReady                                         bool
	PostCount, XPostCount                                     int
	LastAttempt                                               int64
	Stage, Network, Detail, Coverage                          string
	XReading                                                  editor.OwnerReading
	Profile, Text, Name, Headline, Next, Pace                 string
	Ready, Deep, Busy, Writer, Imported, HasProfile, HasPosts bool
	Count, Rev, Today, Limit, Skipped                         int
	Captured, Analyzed, DeepAt                                int64
	Report                                                    ownerReport
	Reading                                                   editor.OwnerReading
	Samples                                                   []ownerPost
	Questions                                                 []ownerQuestion
	Answers                                                   []ownerAnswer
}

func cleanOwnerText(raw string, max int) string {
	raw = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, raw)
	var out []string
	for _, v := range strings.Split(raw, "\n") {
		if s := strings.Join(strings.Fields(v), " "); s != "" {
			out = append(out, s)
		}
	}
	return clip(strings.Join(out, "\n"), max)
}

func ownerField(text, field string) string {
	for _, line := range strings.Split(text, "\n") {
		key, value, found := strings.Cut(line, ":")
		if found && strings.EqualFold(strings.TrimSpace(key), field) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func ownerProfileValid(profile, text string) bool {
	return profileRE.MatchString(profile) && len(voiceWords.FindAllString(text, 4)) >= 4 && len([]rune(text)) >= 20
}

// An interview can be cleared while writing samples remain. Retain only a
// one-way binding to their owner so later pairing cannot silently reassign
// those samples to another profile. Never expose this key to the web view.
func ownerSampleKey(profile string) string {
	if profile == "" {
		return ""
	}
	key := mentionKey(profile)
	if key == "" {
		key = profile
	}
	return digest([]byte("linkedin-owner:" + key))
}

func (b *Board) sampleOwnerChanged(profile string) bool {
	h := &b.Interview
	if h.Profile != "" && !sameProfile(h.Profile, profile) {
		return true
	}
	return h.SampleOwner != "" && h.SampleOwner != ownerSampleKey(profile)
}

// Forget personalized suggestions together with the answers they may
// reflect. Preserve disabled automation and challenge preferences.
func (b *Board) clearInterview() {
	h := &b.Interview
	key := h.SampleOwner
	if key == "" {
		key = ownerSampleKey(h.Profile)
	}
	*h = InterviewLog{Rev: h.Rev + 1, SampleOwner: key}
	b.LinkedInRun = ProfileRun{}
	b.Agent = AgentLog{Off: b.Agent.Off, Quiet: b.Agent.Quiet}
	delete(b.Last, "owner")
	delete(b.Last, "critic")
}

func (b *Board) resetOwner() {
	// A draft prepared before pairing can otherwise be silently rebound to
	// the next profile, including when a manual import precedes that pairing.
	if b.Interview.Profile != "" || b.Interview.SampleOwner != "" {
		for i := range b.Cards {
			c := &b.Cards[i]
			if c.Network == "" && c.Kind == "post" && c.Status == "review" && c.Account == "" {
				c.Status, c.Result = "closed", "The writing profile changed. Prepare a new draft for this account."
				c.Rev++
			}
		}
	}
	b.clearInterview()
	b.Interview.SampleOwner = ""
	b.Samples = ""
	b.Voice = VoiceLog{}
	delete(b.Last, "own")
}

func (b *Board) ingestOwner(profile, text string, now time.Time) {
	text = cleanOwnerText(text, 10000)
	if !ownerProfileValid(profile, text) {
		return
	}
	h := &b.Interview
	if b.sampleOwnerChanged(profile) {
		b.resetOwner()
	}
	h.SampleOwner = ownerSampleKey(profile)
	h.Profile, h.Text, h.Captured, h.Imported = profile, text, now.UnixMilli(), false
	h.Name = clip(ownerField(text, "Name"), 100)
	h.Headline = clip(ownerField(text, "Headline"), 210)
	if h.Headline == "" {
		lines := strings.Split(text, "\n")
		line := lines[0]
		if len(lines) > 1 && len(strings.Fields(line)) <= 4 {
			line = lines[1]
		}
		h.Headline = clip(line, 210)
	}
	b.recordInterview(now)
}

// Restrict this pass to the selected owner's writing. Use first-party sample
// text for a pasted or imported history when profile observations are sparse.
func (b *Board) ownerPosts() []ownerPost {
	if b.Interview.Automatic {
		return b.verifiedPosts("linkedin", b.Interview.Profile, 24)
	}
	var out []ownerPost
	seen := map[string]bool{}
	add := func(raw, url string) {
		if len(out) >= 24 || voiceReject.MatchString(raw) {
			return
		}
		text := strings.Join(strings.Fields(authorWords(raw)), " ")
		if len(voiceWords.FindAllString(text, 5)) < 5 {
			return
		}
		normalized := strings.ToLower(text)
		if seen[normalized] {
			return
		}
		seen[normalized] = true
		out = append(out, ownerPost{clip(text, 1400), url})
	}
	for i := len(b.Items) - 1; i >= 0 && len(out) < 24; i-- {
		o := b.Items[i]
		if o.Kind != "own" || !sameProfile(o.Profile, b.Interview.Profile) || !postRE.MatchString(o.URL) {
			continue
		}
		add(o.Text, o.URL)
		for _, p := range strings.Split(o.Text, "\n\n") {
			seen[strings.ToLower(strings.Join(strings.Fields(authorWords(p)), " "))] = true
		}
	}
	for _, s := range strings.Split(strings.ReplaceAll(b.Samples, "\r\n", "\n"), "\n\n") {
		add(s, "")
	}
	return out
}

func (b *Board) recordInterview(now time.Time) {
	h := &b.Interview
	if !ownerProfileValid(h.Profile, h.Text) {
		return
	}
	samples := b.ownerPosts()
	data, _ := json.Marshal([]any{h.Profile, h.Text, samples})
	fingerprint := digest(data)
	if h.Fingerprint == fingerprint {
		return
	}
	h.Rev++
	h.Fingerprint = fingerprint
	h.Report = ownerReport{}
	if h.Automatic {
		// Insight indexes refer to the prior sample order. Invalidate those
		// references on change without discarding the last cloud report.
		h.Reading.Insights = nil
		// Retain the last cloud result while the agent is refreshing its sources.
		// Never synthesize a replacement from word counts or old pasted samples.
		h.Report.Samples = len(samples)
		h.Report.Summary = h.Reading.Summary
		return
	}
	h.Reading = editor.OwnerReading{}
	h.DeepAt, h.Analyzed = 0, 0
	if len(samples) == 0 {
		return
	}
	h.Analyzed = now.UnixMilli()
	report := ownerReport{Samples: len(samples)}
	var length []int
	counts := map[string]int{}
	for _, o := range samples {
		length = append(length, len(voiceWords.FindAllString(o.Text, -1)))
		if strings.HasSuffix(o.Text, "?") {
			report.Questions++
		}
		for _, label := range strategyLabels(o.Text) {
			counts[label]++
		}
	}
	for label := range counts {
		report.Subjects = append(report.Subjects, label)
	}
	sort.Slice(report.Subjects, func(i, j int) bool {
		a, b := report.Subjects[i], report.Subjects[j]
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a < b
	})
	report.Subjects = report.Subjects[:min(5, len(report.Subjects))]
	report.Words = voiceMedian(length)
	focus := strategyLabels(h.Text)
	report.ProfileFocus = strings.Join(focus[:min(3, len(focus))], ", ")
	report.Summary = fmt.Sprintf("Your LinkedIn headline reads “%s”.", h.Headline)
	if len(report.Subjects) > 0 {
		report.Summary += fmt.Sprintf(" %d of %d writing samples mention %s.", counts[report.Subjects[0]], len(samples), report.Subjects[0])
	}
	if len(samples) == 1 {
		report.Summary += " One example gives only a first impression of your voice."
	} else {
		report.Summary += fmt.Sprintf(" Your median sample is %d words. %d of %d end with a question.", report.Words, report.Questions, report.Samples)
	}
	h.Report = report
}

func (b *Board) ownerReady() bool {
	h := &b.Interview
	return (!h.Automatic || h.DeepAt > 0) && h.Fingerprint != "" && ownerProfileValid(h.Profile, h.Text) && h.Report.Samples > 0 && !b.sampleOwnerChanged(h.Profile)
}
func (b *Board) ownerAnswer(field string) string {
	if !b.ownerReady() {
		return ""
	}
	return b.Interview.Answers[field].Text
}

// An inference never becomes an instruction. Only the owner's saved answer
// is eligible, and the public path has an independent positive scope check.
func (b *Board) ownerContext(public bool) string {
	if !b.ownerReady() {
		return ""
	}
	var entries []ownerAnswer
	for _, v := range b.Interview.Answers {
		if public && (!v.PublicAllowed || v.Scope != "public" || !publicInterviewField(v.Field)) {
			continue
		}
		entries = append(entries, v)
	}
	if len(entries) == 0 {
		return ""
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if (a.Field == "avoid") != (b.Field == "avoid") {
			return a.Field == "avoid"
		}
		if a.At != b.At {
			return a.At > b.At
		}
		return a.ID < b.ID
	})
	prefix := "Private owner preferences. Use for planning only. Never quote or disclose."
	if public {
		prefix = "Owner-approved writing preferences."
	}
	var lines []string
	for _, a := range entries {
		lines = append(lines, a.Label+" — "+clip(strings.Join(strings.Fields(a.Text), " "), 170))
	}
	return clip(prefix+"\n"+strings.Join(lines, "\n"), 900)
}
func publicInterviewField(field string) bool {
	switch field {
	case "voice", "audience", "topics", "challenge", "avoid", "opinions", "experience", "position", "calibration":
		return true
	}
	return false
}

func (b *Board) demoInterview(now time.Time) {
	b.ingestOwner("https://www.linkedin.com/in/circle-demo-owner/", "Name: Robin Taylor\nHeadline: Product leader building tools for software teams\nAbout: I help engineering teams improve code review and developer experience.", now)
}

func (a *Engine) dailyInterview(ctx context.Context) error {
	a.mu.Lock()
	auto := a.st.Real.Interview.Automatic
	x := a.st.Real.XRun.Account != "" && a.xPaired()
	a.mu.Unlock()
	var err error
	if auto {
		err = a.runProfile(ctx, "linkedin", false, false)
	} else {
		err = a.runOwnerAnalysis(ctx, false)
	}
	if x && ctx.Err() == nil {
		err = errors.Join(err, a.runProfile(ctx, "x", false, false))
	}
	return err
}
func (a *Engine) analyzeOwner(ctx context.Context) error {
	return a.runOwnerAnalysis(ctx, true)
}
func (a *Engine) runOwnerAnalysis(ctx context.Context, forced bool) error {
	a.mu.Lock()
	b, cfg := a.st.board(), a.st.Settings
	h := b.Interview
	if !a.st.Live || a.st.Paused || !h.Deep || !b.ownerReady() || !cfg.hasWriter() || cfg.Account != "" && !sameProfile(cfg.Account, h.Profile) {
		a.mu.Unlock()
		if forced {
			return errors.New("complete your profile and post review, connect a writer and enable deeper analysis first")
		}
		return nil
	}
	if !forced && h.DeepAt > 0 {
		a.mu.Unlock()
		return nil
	}
	brief := editor.OwnerBrief{Profile: h.Text}
	for _, s := range b.ownerPosts() {
		brief.Posts = append(brief.Posts, s.Text)
	}
	for _, key := range []string{"goals", "criteria", "geography", "audience", "experience", "opinions", "voice", "topics", "challenge", "admired", "relationships", "avoid", "direction", "position"} {
		if _, ok := h.Answers[key]; !ok && h.Deferred[key] >= 0 && h.Deferred[key] <= a.now().UnixMilli() {
			brief.Unanswered = append(brief.Unanswered, key)
		}
	}
	a.mu.Unlock()
	if len(brief.Unanswered) == 0 {
		if forced {
			return errors.New("your main questions are already covered")
		}
		return nil
	}
	reading, err := a.writer(cfg).Interview(ctx, brief)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cur := a.st.Settings
	if ctx.Err() != nil || a.st.Paused || !a.st.Live || !a.st.Real.Interview.Deep || a.st.Real.Interview.Rev != h.Rev || a.st.Real.Interview.Fingerprint != h.Fingerprint || cur.Account != cfg.Account || cur.AIKey != cfg.AIKey || cur.OpenAI.Active != cfg.OpenAI.Active || cur.OpenAI.Mode != cfg.OpenAI.Mode {
		return ErrStale
	}
	return a.mutate(func(s *State, b *Board) error {
		b.Interview.Reading = reading
		b.Interview.DeepAt = a.now().UnixMilli()
		b.Interview.Rev++
		b.log(a.now(), "Profile analysis ready", "Review the suggested interpretation in Ask Me.", "")
		return nil
	})
}

// Block stale responses from an earlier profile, previous question or
// an editor left open while a fresh capture completed in the background.
func validInterviewValue(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 1200 || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return false
		}
	}
	return true
}
