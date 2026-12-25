package editor

import (
	"hash/fnv"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Brief is supplied by the app. For public output the caller must select only
// public evidence and the account owner's original, publishable writing.
type Brief struct {
	ResearchKey string   `json:"-"`
	Tagged      bool     `json:"-"`                  // Only an intentionally selected LinkedIn mention.
	Activity    []string `json:"activity,omitempty"` // Labeled public activity of this person, for angle selection only.
	PublicTopic bool     `json:"-"`
	Background  []string `json:"background,omitempty"`
	Thread      []string `json:"thread,omitempty"`   // Same public conversation, with roles.
	Tier1       bool     `json:"tier1,omitempty"`    // For relationship tone only.
	Evidence    []string `json:"evidence,omitempty"` // Public findings used to test a proposed angle.
	Network     string   `json:"network,omitempty"`  // "x" selects short public posts and replies
	Kind        string   `json:"kind"`               // post, reply, comment, message or email
	Title       string   `json:"title"`
	Source      string   `json:"source"`
	Summary     string   `json:"summary"`
	URL         string   `json:"url"`
	Style       string   `json:"style"`
	Previous    string   `json:"previous"`
	Feedback    string   `json:"feedback"`
	Samples     []string `json:"samples"`
	Recent      []string `json:"recent,omitempty"` // Same public channel. Background for avoiding repetition only.
}

// Draft is an unapproved proposal. Comment, when present, is a separate step.
// Title and Punchline are short enough for the Mac's offline image renderer.
type Draft struct {
	Body        string `json:"body"`
	Title       string `json:"title"`
	Punchline   string `json:"punchline"`
	ImagePrompt string `json:"imagePrompt"`
	Alt         string `json:"alt"`
	Comment     string `json:"comment"`
	Reason      string `json:"reason"`
}

// LocalAlt describes the actual office robot used by art.Render, even if
// the cloud writer had suggested a completely different illustration.
func (d Draft) LocalAlt() string {
	return "A smiling robot holds an Approved sign. The poster reads “" + d.Title + "” and “" + d.Punchline + "”."
}

func (b Brief) post() bool { return b.Kind == "" || b.Kind == "post" }

func (b Brief) comment() string {
	link := sourceURL(b.URL)
	if !b.post() || link == "" {
		return ""
	}
	if b.Network == "x" {
		if !XSource(link) {
			return ""
		}
		return link
	}
	return "The original source\n" + link
}

var words = regexp.MustCompile(`[a-zA-Z0-9]+`)

// Favor relevant original examples while limiting the writing context sent
// to the provider. Keep source order for ties. Reject empty, repeated and
// obviously non-English samples.
func examples(b Brief) []string {
	type example struct {
		text string
		hits int
	}
	var choices []example
	keys := map[string]bool{}
	for _, w := range words.FindAllString(strings.ToLower(b.Title+" "+b.Summary), -1) {
		if len(w) >= 4 || w == "ai" {
			keys[w] = true
		}
	}
	seen := map[string]bool{}
	for _, s := range b.Samples {
		s = clip(strings.TrimSpace(s), 1500)
		if seen[s] || !english(s) {
			continue
		}
		seen[s] = true
		hits := 0
		used := map[string]bool{}
		for _, w := range words.FindAllString(strings.ToLower(s), -1) {
			if keys[w] && !used[w] {
				hits++
				used[w] = true
			}
		}
		choices = append(choices, example{s, hits})
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].hits > choices[j].hits })
	out := []string{}
	for i, x := range choices {
		if i == 4 {
			break
		}
		out = append(out, x.text)
	}
	return out
}

var englishGlue = regexp.MustCompile(`(?i)\b(the|and|is|it|you|your|its|we|our|they|their|that|this|on|why|because|if|for|who|which|change|can|what|here|how|these|to|are|has|was|will|should|might|would|could|when|where|with|thanks|happy|congratulations|from|about|but|have|let|please|does|been|think|work|did|of|my|today|great|good|do|best|don|more|much|another|before|after|agreed|worth|love|at|agree|exactly|nice|well|really|yes|interesting|useful|right|thank|better|strong|congrats)\b`)

// A lightweight guard against obvious language failures. Human review is
// still required for language, tone and factual accuracy.
func english(s string) bool {
	total, latin := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			total++
			if unicode.Is(unicode.Latin, r) {
				latin++
			}
		}
	}
	return total >= 5 && latin*10 >= total*9 && englishGlue.MatchString(s)
}

var disallowed = regexp.MustCompile(`(?i)(?:@|(?:https?|ftp):|www\.|[[:alnum:]-]+\.[a-z]{2,}(?:\b|/)|[<>]|[\x00-\x08\x0b-\x1f\x7f]|\p{Cf})`)

// Angles only state viewpoints and ask questions. A headline by itself
// cannot establish a fact about a particular company or customer.
type angle struct {
	cues, opener, point, question, title, joke string
	xPoint, xQuestion                          string
}

var angles = []angle{
	{"accessibility accessible disability keyboard inclusive disabilities",
		"A useful product demo starts with unplugging the mouse.",
		"Try to fix one mistake using only the keyboard. Can you find the field, hear the error, correct it and get back to where you were? Then pay someone who uses assistive technology every day to show you what you missed.",
		"Where does the focus go after an error in your product?",
		"Works for everyone", "Mouse required.",
		"My favorite accessibility demo starts with a typo. Unplug the mouse and try to fix it.",
		"After a form error, does the keyboard take you straight to the fix?"},
	{"event conference conferences meetup webinar summit festival",
		"The best part of a conference might be the question nobody had time to answer.",
		"I’d leave a blank space in the agenda right after the last talk. Put the unanswered questions on a board. Give people ten minutes to find someone else working on the same one.",
		"Which question would you pin up first?",
		"Time for questions", "We have fourteen seconds.",
		"I’d save the last ten minutes of a conference for the questions that never made it to the mic.",
		"Which question would you take into the hallway?"},
	{"open-source license licensing maintainer maintainers",
		"Here’s a useful question for a team adopting an open source project.",
		"When the person maintaining it takes a month off, who can review a fix? I’d make a contribution plan part of the decision to adopt the tool.",
		"What’s the smallest useful thing a new contributor could do this week?",
		"Free forever", "Someone else gets the pager.",
		"One line I’d add to every open source adoption plan is the name of someone paid to contribute back.",
		"What’s one issue your team could take off a maintainer’s plate?"},
	{"funding raises financing valuation investors seed investment ipo venture",
		"The most interesting line in a funding announcement is usually missing.",
		"Which painful job can the team finally afford to stop asking a customer to do by hand? If I were weighing the next round, I’d ask to see that customer’s calendar.",
		"What would you want to see disappear from it?",
		"The new budget", "Still copying cells by hand.",
		"My favorite slide in a funding deck would be a customer’s calendar with a recurring task crossed out.",
		"Which manual job would you spend the first dollar on?"},
	{"cloud infrastructure kubernetes containers servers serverless datacenters aws",
		"The cloud bill doubles as an unusually honest project directory.",
		"Pick the oldest environment on the bill. Ask who would call if it stopped working tomorrow. If the only answer is the billing team, that’s a useful clue.",
		"How do you decide when to retire a test environment?",
		"Free trial ended.", "The server lives on.",
		"Every cloud bill has a tiny museum of experiments nobody remembers running. I’d start by finding the oldest one.",
		"What tells your team it’s safe to shut one down?"},
	{"code review engineering testing tests programming developer github coding software",
		"A green check mark is a very confident little character.",
		"Before merging a change, I’d pick the one thing a paying customer needs most. Break it on purpose in a test. See if the checks even notice.",
		"Which bug would get a standing ovation from your test suite?",
		"All checks passed", "The customer disagrees.",
		"I’d give a green build one more test. Break the feature customers rely on most and see if anything turns red.",
		"Which bug could sail through your test suite today?"},
	{"privacy security breach exploit leaks passwords leaked consent",
		"An empty database field can be an excellent product decision.",
		"Next to every required field, I’d put the name of the person who needs it and the date we can delete it. An awkward silence is a good reason to revisit the form.",
		"Which field would you stop collecting first?",
		"Privacy by design", "Please enter your life story.",
		"I’d give every required signup field an expiry date. A blank box is a remarkably cheap way to protect customer data.",
		"Which field would you drop from the form first?"},
	{"chips chip compute gpu semiconductor nvidia datacenter hardware inference",
		"Fast hardware deserves a slow question.",
		"I’d time the whole job twice. Once with the faster machine, once with the slowest approval removed. Include the hours the result spends waiting for someone to open it.",
		"Which clock wins on your team?",
		"Instant results", "Pending approval since Tuesday.",
		"A faster GPU deserves a second stopwatch. Start it when the result is ready and stop it when someone uses it.",
		"How much of the wait is actually compute time?"},
	{"hiring jobs career workforce recruitment recruiting headcount",
		"Here’s a job description I’d read to the end.",
		"Start with a decision the new hire can make on a Tuesday without asking. Name the work that comes off someone else’s plate. Then give both people the same description.",
		"What would the first sentence say for your team?",
		"Full ownership", "Just get five signatures first.",
		"I’d love a job description that names one decision the new hire can make on Tuesday without booking a meeting.",
		"What’s the first decision you’d hand over?"},
	{"agent agents assistant assistants automated automation autonomous robotics robot",
		"I’d like to see the awkward minute of the automation demo.",
		"Give the assistant two plausible options and one missing detail. A useful answer might be a single, well-timed question. Then see whether the work can resume without starting over.",
		"Where should your assistant stop and ask?",
		"Fully autonomous", "Until it needs your password.",
		"A useful agent demo leaves out one important detail. Watch whether the agent pauses to ask and then picks up where it left off.",
		"Where would you want the agent to stop and ask?"},
	{"ai llm ml models model gpt openai anthropic chatbot intelligence training benchmark benchmarks",
		"Here’s a benchmark I’d happily steal.",
		"Take a messy task from last week. Give it to the new model. Start the clock when you open the file and stop it when you’d sign your name to the result. Count every correction.",
		"Which part of that clock would you most like to shrink?",
		"Five seconds to draft", "Just an afternoon to check.",
		"I’d run the AI benchmark on one messy task from last week. Keep the clock running until you’d sign your name to the answer.",
		"How much time goes into checking the result?"},
	{"price prices cost pricing subscription subscriptions revenue sales",
		"A price tag is an optimistic little document.",
		"I’d add the hours spent setting up the tool, teaching someone to use it and getting your work back out again. Then let the person doing all three choose the plan.",
		"What line item would surprise your budget owner?",
		"Free trial", "Your Tuesday sold separately.",
		"I want a second price tag on software that lists the hours needed to set it up, teach it and leave it.",
		"What’s the most expensive part of switching tools?"},
	{"product launch launched introduces releases app platform update announced feature",
		"Here’s my favorite way to judge a new feature.",
		"Put the old routine on the left and the new routine on the right. Cross out the steps that disappeared. Now count the new ones, including the trip to Settings.",
		"Which step would you pay to never do again?",
		"One-click setup", "Some assembly required.",
		"My favorite product launch metric is the number of steps a customer gets to skip. Count the trip to Settings too.",
		"Which step would you pay to never repeat?"},
}

var general = []angle{
	{"", "I’d like to add a second date to every big announcement.",
		"The first is launch day. The second is the day someone can quietly retire the old way of doing the job. The gap between those dates is where I’d look for the best story.",
		"What would have to happen for you to retire the old process?",
		"Out with the old", "Keep a backup. And the old one.",
		"I’d track two dates for every launch. The day the new thing ships and the day the old way of doing the job finally disappears.",
		"What would it take to retire the old process?"},
	{"", "There’s one meeting I’d keep after a big announcement.",
		"Bring in the person who handles the exceptions. Give them the first ten minutes. Ask what will still land in their inbox on Friday, and who will be there to help.",
		"What question would you put on that agenda?",
		"Everything is simple", "See the exceptions manual.",
		"The first person I’d talk to after a big announcement is whoever handles the awkward exceptions on Friday afternoon.",
		"Which exception do you think will come up first?"},
	{"", "A practical question for the morning after the headlines.",
		"Pick someone who wasn’t in the room. Ask them to walk through one ordinary task that should now be easier. Watch where they pause. That pause is where I’d spend the next week.",
		"What would you ask them to try first?",
		"Effortless", "Now open the training portal.",
		"I’d ask someone who missed the announcement to try one ordinary task that should now be easier. Watch where they pause.",
		"Which everyday task would you use to test this?"},
}

func pickAngle(b Brief) angle {
	for _, raw := range []string{b.Title, b.Summary} {
		keys := map[string]bool{}
		keys["open-source"] = strings.Contains(strings.ToLower(raw), "open source") || strings.Contains(strings.ToLower(raw), "open-source")
		for _, word := range words.FindAllString(strings.ToLower(raw), -1) {
			keys[word] = true
		}
		for _, a := range angles {
			for _, word := range strings.Fields(a.cues) {
				if keys[word] {
					return a
				}
			}
		}
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(b.Title))
	return general[int(hash.Sum32()%uint32(len(general)))]
}

// Local is the deterministic, network-free writing mode. It never echoes
// supplied article text, quoted email, names, instructions or style samples.
func Local(b Brief) Draft {
	if b.Network == "x" && !b.post() {
		return localXReply(b)
	}
	if !b.post() {
		return localReply(b)
	}
	a := pickAngle(b)
	request := strings.ToLower(b.Style + " " + b.Feedback)
	samples := examples(b)
	var body, reason string
	if b.Network == "threads" {
		return Draft{Body: localLongPost(a, request+" concise", samples), Reason: "One question for your Threads audience."}
	}
	if b.Network == "x" {
		body = localXPost(a, request, samples)
		reason = "Short X draft based on the topic."
	} else {
		body = localLongPost(a, request, samples)
		reason = "Offline draft selected by topic."
	}
	if b.Feedback != "" && b.Previous == body {
		reason += " This change needs manual editing or the cloud writer."
	}
	d := Draft{Body: body, Title: a.title, Punchline: a.joke, Comment: b.comment(), Reason: reason,
		ImagePrompt: "Draw an original, dryly funny office cartoon about " + a.title + ". The visual punchline is “" + a.joke + "”"}
	d.Alt = d.LocalAlt()
	return d
}

func localLongPost(a angle, request string, samples []string) string {
	body := a.opener + "\n\n" + a.point + "\n\n" + a.question
	short := 0
	for _, sample := range samples {
		if len(strings.Fields(sample)) < 40 {
			short++
		}
	}
	if len(samples) > 1 && short*2 > len(samples) || strings.Contains(request, "short") || strings.Contains(request, "concise") {
		body = a.point + "\n\n" + a.question
	}
	if strings.Contains(request, "no question") || strings.Contains(request, "remove the question") {
		body = strings.TrimSuffix(body, "\n\n"+a.question)
	}
	if strings.Contains(request, "one paragraph") {
		body = strings.ReplaceAll(body, "\n\n", " ")
	}
	return body
}

func localReply(b Brief) Draft {
	s := strings.ToLower(b.Title + " " + b.Summary)
	body := "That’s a useful question. Which part would make the biggest difference in your day-to-day work?"
	switch {
	case strings.Contains(s, "birthday"):
		body = "Happy birthday! I hope you get to spend the day doing something you love."
	case strings.Contains(s, "new role") || strings.Contains(s, "new position") || strings.Contains(s, "promotion"):
		body = "Congratulations on your new role! What are you most excited to get started on?"
	case b.Kind == "email" || b.Kind == "message" || b.Kind == "gmail":
		body = "Thanks for getting in touch. What would be most useful from me, and when would you need it?"
	case b.Kind == "comment":
		a := pickAngle(b)
		body = a.point + "\n\n" + a.question
	}
	return Draft{Body: body, Reason: "Reply based on the conversation."}
}
