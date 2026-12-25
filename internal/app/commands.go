package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/local/circle/internal/art"
	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/editor"
)

type Params struct {
	planAuth                                                                                                                                  PlanAuth
	archiveInput                                                                                                                              *archiveInput
	googleAuth                                                                                                                                GoogleAuth
	PublicTopic                                                                                                                               bool
	After                                                                                                                                     int64
	Review                                                                                                                                    *ReviewPlan
	telegram                                                                                                                                  *telegramPermit
	feedProof                                                                                                                                 string
	Site, Action                                                                                                                              string
	Enabled                                                                                                                                   bool
	Interview                                                                                                                                 interviewParams
	Scout                                                                                                                                     scoutParams
	Radar                                                                                                                                     radarParams
	Mission                                                                                                                                   missionParams
	Research                                                                                                                                  researchParams
	Agent                                                                                                                                     agentParams
	Trip                                                                                                                                      tripParams
	Memory                                                                                                                                    memoryParams
	Amplify                                                                                                                                   amplifyParams
	Format                                                                                                                                    formatParams
	Publish                                                                                                                                   *Publication
	phone                                                                                                                                     *phoneSession
	Text, Data                                                                                                                                string
	MonitorMinutes                                                                                                                            int
	Thread                                                                                                                                    []string
	Selected                                                                                                                                  []cardKey
	Network, XProfile                                                                                                                         string
	XWrite                                                                                                                                    bool
	XPosts                                                                                                                                    int
	OtherID, Kind                                                                                                                             string
	Cadence                                                                                                                                   int
	Muted                                                                                                                                     bool
	ID, Name, Profile, Email, Note, Body, Alt, Comment, Feedback, Title, URL, Source, Summary, Style, Samples, Key, Account, ClientID, Secret string
	Rev, Posts                                                                                                                                int
	Live, Write, Auto, CloudImages, Clear, Allow, Send, Reset                                                                                 bool
	At                                                                                                                                        int64
}

// These proposals bind exact reviewed details to an event, source or permission.
// Their dedicated editors and direct edits preserve that binding.
func (c Card) directEditOnly() bool {
	return c.Scout != nil || c.FormatID != "" || c.Amplify != nil || c.Trip != nil || c.Memory != nil
}

func (a *Engine) Handle(method string, p Params) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if method == "draftCheck" {
		return a.readDraftCheck(p)
	}
	if method == "logTail" || method == "clearLog" {
		if p.phone != nil || p.telegram != nil || p.Live != a.st.Live {
			return nil, ErrStale
		}
		if method == "clearLog" {
			if !p.Live {
				return nil, ErrStale
			}
			a.liveLog.clear()
			a.emit("changed", nil)
			return true, nil
		}
		return a.liveLog.tail(a.st.Live, p.After), nil
	}
	if p.telegram != nil && !a.okTelegram(method, p) {
		return nil, ErrStale
	}
	if p.phone != nil && (p.phone != a.Phone || !p.phone.valid() || a.st.Paused) {
		return nil, ErrStale
	}
	a.prune()
	now := a.now()
	s := &a.st
	b := s.board()
	if method == "state" {
		v := a.view()
		if s.Live && p.phone == nil && p.telegram == nil && len(a.liveLog.checks) > 0 {
			counts := make(map[string]int, len(a.liveLog.checks))
			for key, check := range a.liveLog.checks {
				counts[key] = len(check.report.Readings)
			}
			v["DraftChecks"] = counts
		}
		v["Topics"] = b.currentTopics(b.Items, now)
		proposals := map[string][]Candidate{}
		for _, c := range b.Cards {
			if c.Network == "" && c.Kind == "post" && c.Status == "review" {
				proposals[c.ID] = mentionCandidates(b, c, now)
			}
		}
		v["Suggestions"] = proposals
		data, err := json.Marshal(v)
		a.restoreLargeFeed()
		return json.RawMessage(data), err
	}
	if method == "confirm" {
		if ch := a.prompts[p.ID]; ch != nil {
			delete(a.prompts, p.ID)
			ch <- p.Allow
		}
		return true, nil
	}
	if p.Live != s.Live {
		return nil, ErrStale
	}
	switch {
	case method == "giphyApply" && a.giphyOnly:
		return a.applyGiphy(p, now)
	case a.giphyOnly && (method == "astraImageKey" || method == "newArt"):
		return nil, errGiphyOnly
	case strings.HasPrefix(method, "roam"):
		return a.roamCommand(method, p)
	case strings.HasPrefix(method, "telegram"):
		return a.telegramCommand(method, p)
	case strings.HasPrefix(method, "threads"):
		return a.threadsCommand(method, p)
	case strings.HasPrefix(method, "overnight") || strings.HasPrefix(method, "edition"):
		return a.overnightCommand(method, p)
	case strings.HasPrefix(method, "backup"):
		return a.backupCommand(method, p)
	case method == "perspectives":
		return a.perspectives(p, a.writer(s.Settings))
	case method == "feedReporting":
		return a.configureReports(p)
	case method == "feedScan" || method == "feedOptions" || method == "feedRetry":
		return a.feedCommands(method, p)
	case strings.HasPrefix(method, "interview"):
		return a.interviewCommand(method, p)
	case strings.HasPrefix(method, "scout"):
		return a.scoutCommand(method, p)
	case strings.HasPrefix(method, "radar"):
		return a.radarCommand(method, p)
	case strings.HasPrefix(method, "mission"):
		return a.missionCommand(method, p)
	case strings.HasPrefix(method, "research"):
		return a.researchCommand(method, p)
	case strings.HasPrefix(method, "agent"):
		return a.agentCommand(method, p)
	case method == "tripsDraft" || method == "tripsRSVP" || method == "tripsICS":
		return a.tripsCommand(method, p)
	case strings.HasPrefix(method, "memory"):
		return a.memoryCommand(method, p)
	case strings.HasPrefix(method, "intel"):
		return a.intelCommand(method, p)
	case strings.HasPrefix(method, "amplify"):
		return a.amplifyCommand(method, p)
	case strings.HasPrefix(method, "format"):
		return a.formatCommand(method, p)
	case strings.HasPrefix(method, "media"):
		return a.mediaCommand(method, p)
	case strings.HasPrefix(method, "hub"):
		return a.hubCommand(method, p)
	case strings.HasPrefix(method, "idea"):
		return a.ideaCommand(method, p)
	case strings.HasPrefix(method, "archive"):
		return a.archiveCommand(method, p)
	case strings.HasPrefix(method, "phone"):
		if !s.Live {
			return nil, ErrStale
		}
		return a.phoneCommand(method, p)
	case strings.HasPrefix(method, "astra"):
		if !s.Live {
			return nil, ErrStale
		}
		return a.astraCommand(method, p)
	case strings.HasPrefix(method, "agenda"):
		return a.agendaCommand(method, p)
	case strings.HasPrefix(method, "strategy"):
		return a.strategyCommand(method, p)
	case strings.HasPrefix(method, "relations"):
		return a.relationsCommand(method, p)
	case strings.HasPrefix(method, "sources"):
		return a.sourcesCommand(method, p)
	case method == "batch":
		return a.batch(p, now)
	case method == "alternatives" || method == "newArt" || method == "adapt" || method == "thread":
		return a.studioCommand(method, p)
	}
	if method == "image" {
		if c := b.card(p.ID); c != nil && c.Rev == p.Rev && len(c.Image) > 0 {
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.Image), nil
		}
		return nil, ErrStale
	}
	if !s.Live {
		switch method {
		case "captureOwner", "analyzeOwner", "pairX", "unlinkX", "readX", "pair", "unlink", "options", "install", "connect", "gmail", "news", "read", "daily", "disconnectMail":
			return nil, errors.New("Switch to your personal workspace first.")
		}
	}
	switch method {
	case "browserTab":
		return a.browserTab(p)
	case "install":
		return true, bridge.Install()
	case "networkGrowth", "captureOwner", "analyzeOwner", "readX", "read", "news", "connect", "gmail", "daily", "generate", "revise", "suggest":
		if s.Paused {
			return nil, errors.New("Resume the agent to start a new task.")
		}
		if method == "networkGrowth" && (!s.Live || !a.growthAvailable(now)) {
			return nil, errGrowthUnavailable
		}
		if method == "revise" {
			if err := a.revisionReady(p); err != nil {
				return nil, err
			}
		}
		if method == "captureOwner" || method == "analyzeOwner" {
			if p.Network == "" {
				p.Network = a.profileNetwork()
			}
			if p.Network != "linkedin" && p.Network != "x" {
				return nil, ErrStale
			}
			if method == "captureOwner" && p.Network == "x" && !a.xPaired() {
				return nil, errors.New("Circle is waiting to verify the paired X account. Check Accounts for its status.")
			}
		}
		if (method == "captureOwner" && p.Network != "x" || method == "read") && !a.paired() {
			return nil, errors.New("Circle is waiting to verify the paired LinkedIn account. Check Accounts for its status.")
		}
		if method == "readX" && !a.xPaired() {
			return nil, errors.New("Circle is waiting to verify the paired X account. Check Accounts for its status.")
		}
		return a.startJob(method, p)
	}
	err := a.mutate(func(s *State, b *Board) error {
		cfg := &s.Settings
		switch method {
		case "merge", "split", "cadence":
			if len(a.busy) > 0 {
				return errors.New("Finish the current job before changing contacts.")
			}
			return b.contactAction(method, p, now)
		case "social":
			return b.socialDraft(p, cfg.Account, s.Live, now)
		case "workspace":
			if len(a.busy) > 0 {
				return errors.New("Wait for the current tasks to finish or pause them first.")
			}
			if s.Live {
				expireApprovals(b, now, "gmail")
				expireApprovals(b, now, "threads")
				expireApprovals(b, now, "x")
				expireApprovals(b, now, "linkedin")
			}
			a.stopPhone()
			a.sourceImport = nil
			a.mediaStage = nil
			a.archive = nil
			s.Live = !s.Live
		case "resetDemo":
			if s.Live {
				return ErrStale
			}
			s.Demo = demo(now)
		case "pause":
			s.Paused = !s.Paused
			if s.Paused {
				a.stopPhone()
				b.log(now, "Agent paused", "New dispatches and scheduled checks are on hold.", "")
			} else {
				b.log(now, "Agent resumed", "Scheduled checks can continue.", "")
			}
		case "options":
			if p.Review != nil {
				if err := b.setReviewPlan(*p.Review); err != nil {
					return err
				}
			}
			if p.Posts < 1 || p.Posts > 4 {
				return errors.New("Choose one to four posts a day.")
			}
			if p.XPosts < 0 || p.XPosts > 4 {
				return errors.New("Choose zero to four X posts a day.")
			}
			if p.XWrite && !a.xPaired() && !cfg.XWrite {
				return errors.New("Pair X before enabling approved X actions.")
			}
			if (!p.Write && cfg.Write || !p.XWrite && cfg.XWrite) && a.busy["send"] {
				return errors.New("Pause active delivery before changing access. Check Activity for the result.")
			}
			if p.Write && !a.paired() && !cfg.Write {
				return errors.New("Pair an active LinkedIn profile before enabling publishing.")
			}
			cfg.Auto = p.Auto
			cfg.Write = p.Write
			cfg.Posts = p.Posts
			switch p.MonitorMinutes {
			case 0, 30, 60, 120, 240:
				cfg.MonitorMinutes = p.MonitorMinutes
			default:
				return errors.New("Choose a monitoring interval from Settings.")
			}
			cfg.XWrite, cfg.XPosts = p.XWrite, p.XPosts
			if !cfg.XWrite {
				expireApprovals(b, now, "x")
			}
			cfg.Style = clip(p.Style, 1200)
			cfg.CloudImages = !a.giphyOnly && p.CloudImages && cfg.AIKey != ""
			if !cfg.Write {
				expireApprovals(b, now, "linkedin")
			}
		case "samples":
			if p.Network == "x" {
				b.XSamples = clip(p.Samples, 48000)
			} else {
				b.Samples = clip(p.Samples, 48000)
			}
		case "pairX", "unlinkX":
			return a.configureX(method, p, now)
		case "pair":
			if a.Hello.Installation == "" || p.Account != a.Hello.Account || !profileRE.MatchString(p.Account) {
				return errors.New("Circle hasn’t verified this LinkedIn account yet. Check Accounts for its status.")
			}
			if cfg.Account != "" && cfg.Account != p.Account {
				return errors.New("Disconnect the previous profile first.")
			}
			if a.pairingBlocked("linkedin") {
				return errors.New("Finish the current task before pairing.")
			}
			expireApprovals(b, now, "linkedin")
			if b.sampleOwnerChanged(p.Account) {
				b.resetOwner()
			}
			for i := range b.Cards {
				v := &b.Cards[i]
				if v.Network == "" && v.Kind == "post" && v.Status == "review" && v.Account == "" {
					b.bindPostAuthor(v, p.Account)
				}
			}
			cfg.Installation = a.Hello.Installation
			cfg.Account = p.Account
			cfg.Write = p.Write
			cfg.Auto = p.Auto
			b.log(now, "LinkedIn paired", p.Account, p.Account)
		case "unlink":
			if len(a.busy) > 0 {
				return errors.New("Finish the active task first.")
			}
			cfg.Installation = ""
			cfg.Account = ""
			cfg.Write = false
			if cfg.XAccount == "" && !cfg.Threads.connected() {
				cfg.Auto = false
			}
			expireApprovals(b, now, "linkedin")
			b.dropObservations("")
			if cfg.XAccount == "" && !cfg.Threads.connected() {
				delete(b.Last, "daily")
			}
			for _, key := range []string{"feed", "notifications", "own", "profile", "owner", "catchup", "waitingLinkedIn"} {
				delete(b.Last, key)
			}
			b.resetOwner()
			b.Archive = archiveData{}
			a.archive = nil
			for i := range b.Cards {
				v := &b.Cards[i]
				if v.Network == "" && v.Kind != "email" && v.Status == "review" && v.Account != "" {
					v.Status = "closed"
					v.Rev++
					v.Result = "Account unpaired. Prepare a new draft after pairing."
				}
			}
			b.FeedPreviews = nil
			b.clearLinkedInImpact()
			b.clearStrategy("")
			b.forgetRelations("LinkedIn")
			for i := range b.People {
				b.People[i].Checked = 0
			}
			b.log(now, "LinkedIn unpaired", "LinkedIn checks disabled. Saved contacts remain in this workspace.", "")
		case "disconnectMail":
			return a.forgetMail(b)
		case "star":
			for i := range b.People {
				q := &b.People[i]
				if q.ID == p.ID {
					q.Star = !q.Star
					return nil
				}
			}
			return ErrStale
		case "person":
			name := clip(p.Name, 100)
			profile := strings.TrimSpace(p.Profile)
			if profile != "" {
				profile = strings.TrimSuffix(profile, "/") + "/"
			}
			email := strings.TrimSpace(p.Email)
			xp := normalizeXProfile(p.XProfile)
			if strings.TrimSpace(p.XProfile) != "" && xp == "" {
				return errors.New("Use an X handle or a link such as https://x.com/handle.")
			}
			if name == "" || email == "" && profile == "" && xp == "" {
				return errors.New("Add a name and a profile URL or email.")
			}
			if profile != "" && !profileRE.MatchString(profile) {
				return errors.New("Use a full https://www.linkedin.com/in/…/ profile link.")
			}
			if email != "" {
				addr, err := mail.ParseAddress(email)
				if err != nil || addr.Address != email {
					return errors.New("Enter one email address.")
				}
			}
			for _, person := range b.People {
				if person.ID != p.ID && (email != "" && strings.EqualFold(person.Email, email) || profile != "" && sameProfile(profile, person.Profile) || xp != "" && xp == person.XProfile) {
					return errors.New("This identity is already saved. Edit that person instead.")
				}
			}
			if p.ID != "" {
				for i := range b.People {
					q := &b.People[i]
					if q.ID == p.ID {
						if q.Name != name || q.Profile != profile || q.XProfile != xp || q.Email != email {
							if len(a.busy) > 0 {
								return errors.New("Wait for active work before changing an identity.")
							}
							if err := b.invalidateContact(*q, now); err != nil {
								return err
							}
						}
						if q.Profile != profile || q.XProfile != xp || q.Email != email {
							q.LinkedOrigin = nil
							q.Cadence = 0
							q.LastTouch = 0
						}
						if q.Profile != profile {
							q.Export = nil
							q.LastTag = 0
							q.Checked = 0
						}
						if q.XProfile != xp {
							q.XProfile = xp
							q.XChecked = 0
							q.Follower, q.Following = false, false
						}
						q.Name = name
						q.Profile = profile
						q.Email = email
						if q.Note != p.Note {
							q.Note = clip(p.Note, 400)
						}
						return nil
					}
				}
				return ErrStale
			}
			q := b.person(name, email, profile)
			q.XProfile = xp
			q.Star = true
			q.Note = clip(p.Note, 400)
		case "approve", "deny", "removeReferral", "edit", "cancel", "manual", "reconcile", "restoreXPost", "retryDelivery":
			if a.revising != "" && a.revising == p.ID {
				return errors.New("Wait for the revised preview.")
			}
			c := b.card(p.ID)
			if c == nil || c.Rev != p.Rev {
				return ErrStale
			}
			if c.FormatID != "" && (method == "manual" || method == "edit") {
				return errors.New("Open Formats to review this package.")
			}
			if method == "retryDelivery" {
				return a.queueRetry(b, c, p, now)
			}
			if method == "restoreXPost" {
				if !a.canRestoreXPost(*c, now) {
					return ErrStale
				}
				c.Status, c.ApprovedHash, c.Result = "review", "", ""
				c.RetrySeal, c.RetryFrom = "", ""
				c.At, c.Approved, c.Expires = 0, 0, 0
				c.Rev++
				b.log(now, "X post returned to review", c.Title, "")
				return nil
			}
			if method == "reconcile" {
				if !c.needsDeliveryCheck() {
					return ErrStale
				}
				c.Status = "closed"
				c.Result = "Dismissed from Review."
				b.log(now, "Dismissed", c.Title, c.Permalink)
				return nil
			}
			if method == "cancel" && c.Status == "retrying" {
				c.cancelRetry()
				b.log(now, "Retry canceled", c.Title, c.Permalink)
				return nil
			}
			if method == "cancel" && c.Status == "approved" {
				c.Status = "review"
				c.Rev++
				c.ApprovedHash = ""
				c.At = 0
				b.log(now, "Approval canceled", c.Title, "")
				return nil
			}
			if c.Status != "review" || c.Day != day(now) {
				return ErrStale
			}
			switch method {
			case "removeReferral":
				if c.Referral == nil || p.phone != nil || p.telegram != nil {
					return ErrStale
				}
				c.removeReferral()
				if err := c.validate(); err != nil {
					return err
				}
				b.log(now, "Recommendation removed", c.Title, c.URL)
			case "deny":
				if c.Kind == "discussion" {
					b.discussionDecision(*c, false, now)
				}
				c.Status = "denied"
				b.log(now, "Denied", c.Title, "")
			case "edit":
				c.PreviousBody, c.PreviousComment = c.Body, c.Comment
				c.Feedback = clip(p.Feedback, 1500)
				c.Body = strings.TrimSpace(p.Body)
				if c.Referral != nil && !strings.Contains(c.Body, "@") {
					c.Referral = nil
				}
				if c.newMail() && p.Title != "" {
					c.Title = strings.TrimSpace(p.Title)
				}
				if !a.giphyOnly || c.GiphyID == "" && !c.giphyPending() {
					c.Alt = strings.TrimSpace(p.Alt)
				}
				if p.Thread != nil {
					c.Thread = append([]string(nil), p.Thread...)
				}
				c.Comment = strings.TrimSpace(p.Comment)
				c.Rev++
				c.At = p.At
				if c.Network == "" && c.Kind == "post" {
					if err := setMention(b, c, p.Profile, now); err != nil {
						return err
					}
				}
				if c.GiphyID != "" && (c.Publish != nil && c.needsStill() || c.GiphyQuery != "" && c.Body != c.PreviousBody) {
					c.awaitGiphy()
				}
				if err := c.validate(); err != nil {
					return err
				}
				b.log(now, "Revision ready", c.Title, "")
			case "manual":
				c.Status = "closed"
				c.Result = "Marked done by you."
				b.log(now, "Done outside Circle", c.Title, c.URL)
			case "approve":
				return a.approveLocked(s, b, c, now)
			}
		default:
			return errors.New("Unknown operation.")
		}
		return nil
	})
	if err == nil && (method == "pair" || method == "pairX") && !a.st.Paused && a.Hello.Version == bridge.TabVersion {
		net := "linkedin"
		if method == "pairX" {
			net = "x"
		}
		_, _ = a.startJob("captureOwner", Params{Live: true, Network: net})
	} else if err == nil && method == "pair" && !a.st.Paused && a.Hello.supportsFormats() && !a.st.Real.ownerReady() {
		_, _ = a.startJob("captureOwner", Params{Live: true})
	}
	if err == nil && method == "pause" && a.st.Paused && a.cancelRoam != nil {
		a.cancelRoam()
	}
	if err == nil && method == "pause" && a.st.Paused && a.active != "" && a.Link != nil {
		go a.Link.Send(Object{"type": "pause", "id": a.active})
	}
	if err == nil && (method == "approve" || method == "retryDelivery" || method == "pause") {
		go a.Tick()
	}
	return true, err
}
func expireApprovals(b *Board, t time.Time, channel string) {
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Status == "retrying" && channel == c.channel() {
			c.cancelRetry()
			b.log(t, "Retry canceled", c.Title, c.Permalink)
		}
		if c.Status == "approved" && channel == c.channel() {
			c.Status = "review"
			c.ApprovedHash = ""
			c.Rev++
			b.log(t, "Approval cleared", c.Title, "")
		}
	}
}
func (a *Engine) allowed(c Card) error {
	if a.giphyOnly && c.Permalink == "" {
		if err := a.st.board().giphyApproval(c); err != nil {
			return err
		}
	}
	if publishKind(c.Kind) && (c.Network == "x" || c.Network == "") {
		if a.localBrowser() && c.Kind != "message" && !(c.Network == "x" && (c.Kind == "comment" || c.Kind == "post") && c.Referral == nil && c.Publish == nil) {
			return errors.New("Connect OpenAI in Accounts for this action. Apple Intelligence supports approved LinkedIn messages, X replies and standard X image posts.")
		}
		if err := a.publisherReady(); err != nil {
			return err
		}
	}
	cfg := a.st.Settings
	b := a.st.board()
	if c.Publish != nil && !a.Hello.supportsFormats() {
		return errors.New("Connect Circle Bridge " + bridge.TabVersion + " in Chrome to publish this format.")
	}
	if err := b.guardPackage(c, a.now()); err != nil {
		return err
	}
	if err := b.validRelationCard(c, a.now()); err != nil {
		return err
	}
	if b.isMuted(c.Profile, "") || c.Kind == "email" && b.isMuted("", c.Name) || b.isMuted(c.MentionURL, "") {
		return errors.New("This contact is muted. Update their contact before approval.")
	}
	if c.Network == "threads" {
		return cfg.Threads.allowed(c)
	}
	if c.Network == "x" {
		return a.allowedX(c)
	}
	if c.Network != "" {
		return ErrStale
	}
	if c.Kind == "email" {
		if c.newMail() && cfg.Gmail.CanSend && cfg.Email == c.Account {
			return nil
		}
		if c.Mail == nil || !cfg.Gmail.CanSend || cfg.Email != c.Account || c.Mail.Account != cfg.Email || !c.Mail.CanReply {
			return errors.New("Connect the correct Gmail account with sending enabled and check the thread.")
		}
		return nil
	}
	if c.Kind != "post" && c.Kind != "comment" && !isSocial(c.Kind) {
		return errors.New("This card has no supported delivery method.")
	}
	if !cfg.Write || !a.paired() || c.Account != cfg.Account {
		return errors.New("Pair this account and allow approved LinkedIn actions in Settings. Create a new draft if the account changed.")
	}
	if isSocial(c.Kind) {
		return b.socialCheck(c)
	}
	if c.Kind == "comment" && (!postRE.MatchString(c.URL) || c.Target == "" || c.Name == "") {
		return errors.New("This comment has no verified post target.")
	}
	if c.Kind == "post" {
		return checkMention(a.st.board(), c, a.now())
	}
	if c.Referral == nil && strings.Contains(c.Body, "@") {
		return errors.New("Use the mention selector for original posts. Remove @names from comments.")
	}
	return nil
}
func (a *Engine) startJob(name string, p Params) (any, error) {
	if a.busy["networkGrowth"] || name == "networkGrowth" && (len(a.busy) > 0 || a.active != "" || a.deliveryNearLocked(a.now())) {
		return nil, errors.New("Wait for the current task or scheduled delivery to finish.")
	}
	if (name == "analyzeOwner" || name == "captureOwner") && (a.busy["analyzeOwner"] || a.busy["astra"]) {
		return nil, errors.New("Wait for the active profile or account task.")
	}
	if a.busy["roam"] && (name == "captureOwner" || name == "read" || name == "readX" || name == "feedScan" || name == "monitor") {
		return nil, errors.New("Wait for the discussion scan to finish.")
	}
	if a.busy["captureOwner"] || a.busy[name] || a.busy["daily"] || a.busy["monitor"] || ((name == "generate" || name == "revise" || name == "suggest" || name == "hubRun") && a.busy["astra"]) || name == "daily" && len(a.busy) > 0 {
		return nil, errors.New("A task is already running. Check Activity.")
	}
	if (name == "connect" || name == "gmail") && (a.busy["send"] || a.busy["connect"] || a.busy["gmail"]) {
		return nil, errors.New("An account task is already running.")
	}
	if (name == "captureOwner" || name == "read" || name == "readX" || name == "feedScan" || name == "daily" || name == "monitor") && (a.busy["send"] || a.busy["read"] || a.busy["readX"] || a.busy["feedScan"]) {
		return nil, errors.New("Chrome is busy. Check Activity for progress.")
	}
	profileJob := (name == "captureOwner" || name == "analyzeOwner") && (a.Hello.Version == bridge.TabVersion || a.st.Real.Interview.Automatic || p.Network == "x")
	budget := 12 * time.Minute
	if name == "feedScan" {
		budget = 19 * time.Minute
	}
	if profileJob {
		budget = 21 * time.Minute // Profile navigation, post history, then analysis.
		if p.Network == "" {
			p.Network = a.profileNetwork()
		}
		stage := "readingProfile"
		if p.Network == "x" {
			stage = "readingPosts"
		}
		if name == "analyzeOwner" {
			stage = "analyzing"
		}
		a.profileProgress = profileProgress{p.Network, stage}
	}
	if name == "revise" {
		a.revising = p.ID
	}
	a.busy[name] = true
	a.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), budget)
		defer cancel()
		var err error
		switch {
		case profileJob:
			err = a.runProfile(ctx, p.Network, name == "captureOwner", name == "analyzeOwner")
		default:
			switch name {
			case "captureOwner":
				err = a.captureOwner(ctx)
				if err == nil {
					err = a.dailyInterview(ctx)
				}
			case "analyzeOwner":
				err = a.analyzeOwner(ctx)
			case "hubRun":
				err = a.discover(ctx, p)
			case "ideaPlan":
				err = a.findIdeas(ctx, p)
			case "feedScan":
				if p.Action == "verifyRecovery" && !p.Auto {
					ctx = context.WithValue(ctx, feedRunKey{}, feedRunMode{check: true})
				}
				err = a.scanFeedsFor(ctx, p.Allow, p.Site, p.Auto)
			case "networkGrowth":
				err = a.runGrowth(ctx, nil)
			case "monitor":
				err = a.monitor(ctx)
			case "readX":
				err = a.readX(ctx, p.Source, p.Profile)
			case "read":
				err = a.read(ctx, p.Source, p.Profile)
			case "news":
				err = a.fetch(ctx)
			case "daily":
				err = a.daily(ctx, p.Allow)
			case "connect", "gmail":
				err = a.mail(ctx, p, name == "connect")
			case "generate", "revise", "suggest":
				err = a.write(ctx, name, p)
			}
		}
		a.mu.Lock()
		if profileJob {
			a.profileProgress = profileProgress{}
		}
		defer a.mu.Unlock()
		if name == "revise" {
			a.revising = ""
		}
		if name == "suggest" && p.feedProof != "" && errors.Is(err, editor.ErrNoContribution) {
			a.trace(p.Network, "Editor", "Feed", "Skipped a reply with nothing to add", "done", "")
			err = nil
		}
		if err != nil {
			a.finishLogJob(name, "failed")
		} else if profileJob && name == "captureOwner" && a.st.Real.profileRun(p.Network).ScanIssue != "" {
			a.finishLogJob(name, "blocked")
		} else {
			a.finishLogJob(name, "done")
		}
		delete(a.busy, name)
		if name == "daily" && !p.Allow {
			a.scheduleDiscussions(true)
		}
		if err != nil {
			_ = a.mutate(func(s *State, b *Board) error { b.log(a.now(), "Task stopped", err.Error(), ""); return nil })
			a.emit("notice", err.Error())
		}
		a.changed()
	}()
	return true, nil
}
func (a *Engine) write(ctx context.Context, method string, p Params) error {
	if method == "revise" {
		return a.revise(ctx, p, nil)
	}
	a.mu.Lock()
	if err := a.checkEditorialDraft(ctx, p); err != nil {
		a.mu.Unlock()
		return err
	}
	s := a.st
	b := s.board()
	cfg := s.Settings
	now := a.now()
	c := Card{Kind: "post", At: p.At, Title: clip(p.Title, 160), Source: clip(p.Source, 100), URL: p.URL, Target: clip(p.Summary, 3000), Account: cfg.Account, Name: "Your LinkedIn profile", Day: day(now)}
	if !s.Live {
		c.Account = "Demo profile"
	}
	if p.Network == "x" {
		c.Network, c.Account, c.Name = "x", cfg.XAccount, "Your X account"
		if !s.Live {
			c.Account = demoXAccount
		}
	} else if p.Network == "threads" {
		if !s.Live || !cfg.Threads.connected() {
			a.mu.Unlock()
			return errors.New("Connect Threads in Accounts before drafting.")
		}
		c.Network, c.Account, c.Name = "threads", cfg.Threads.Profile.ID, "@"+cfg.Threads.Profile.Username
	} else if p.Network != "" && p.Network != "linkedin" {
		a.mu.Unlock()
		return errors.New("Unknown publication destination.")
	}
	switch method {
	case "suggest":
		if p.feedProof != "" && !a.canAnalyzeFeed() {
			a.mu.Unlock()
			return ErrStale
		}
		var found bool
		for _, o := range b.Items {
			if o.ID == p.ID && (c.Network == "" && o.Kind == "post" && postRE.MatchString(o.URL) || c.Network == "x" && validXTarget(o, c.Account)) {
				if b.isMuted(o.Profile, "") {
					a.mu.Unlock()
					return errors.New("Contact is muted.")
				}
				c.Kind = "comment"
				c.Profile, c.EvidenceID = o.Profile, o.ID
				c.Name = o.Author
				c.Title = "Comment on " + o.Author + "’s post"
				c.URL = o.URL
				c.Target = o.Text
				site := "linkedin"
				if c.Network == "x" {
					site = "x"
				}
				fp := a.feed.posts[feedKey(site, c.Account, o.URL)]
				if p.feedProof != "" && (fp == nil || a.feedSignature(fp) != p.feedProof || !a.currentFeedTarget(fp)) {
					a.mu.Unlock()
					return ErrStale
				}
				if fp != nil && fp.Public && fp.Analyzed > 0 && fp.Text == o.Text && fp.Insight.Angle != "" && s.Live && p.Feedback == "" {
					p.Feedback = angleHint + editor.InsightText(fp.Insight.Angle)
				}
				c.Source = "LinkedIn"
				if c.Network == "x" {
					if c.Account == "" {
						a.mu.Unlock()
						return errors.New("Pair your X account to reply.")
					}
					c.Source = "X"
					if p.feedProof != "" && fp != nil && fp.Insight.AdviceRequest {
						c.Source = "X timeline"
					}
					c.Title = "Reply to " + o.Author + " on X"
				}
				found = true
				break
			}
		}
		if !found {
			a.mu.Unlock()
			return ErrStale
		}
	default:
		if c.Title == "" || c.URL != "" && !validURL(c.URL) {
			a.mu.Unlock()
			return errors.New("Provide an angle and an optional HTTPS source link.")
		}
	}
	voice := b
	if c.Network == "threads" {
		if !s.Live || !cfg.Threads.connected() || cfg.Threads.Profile.ID != c.Account || "@"+cfg.Threads.Profile.Username != c.Name {
			a.mu.Unlock()
			return ErrStale
		}
		// Reuse the owner's short-form voice, falling back to LinkedIn.
		if b.XSamples != "" {
			voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
		}
	}
	if c.Network == "x" {
		voice = &Board{Samples: b.XSamples, Voice: b.XVoice}
		if c.Kind == "post" && c.URL != "" && !editor.XSource(c.URL) {
			a.mu.Unlock()
			return errors.New("Choose a single public HTTPS link for the X source reply.")
		}
	}
	samples := strings.Split(voice.Samples, "\n\n")
	if c.Kind == "post" {
		cfg.Style = b.editorialStyle(voice, c.Network, c.Title, cfg.Style, now)
		if !a.giphyOnly && method == "generate" && s.Live && cfg.CloudImages && cfg.AIKey != "" && cfg.hasWriter() {
			c.ImageCue = b.adaptiveArt(c.Network, now)
		}
	}

	posts, n := 0, 0
	for _, v := range b.Cards {
		if v.Day == day(now) && v.pool() == generalPool {
			n++
			if v.Kind == "post" && v.Network == c.Network {
				posts++
			}
		}
	}
	if n >= generalDailyLimit || c.Kind == "post" && posts >= 4 {
		a.mu.Unlock()
		return errors.New("No daily slot available. There are 20 regular cards per day and up to four posts per network.")
	}
	if s.Paused {
		a.mu.Unlock()
		return errors.New("Agent paused.")
	}
	agentDraft := s.Live && cfg.hasWriter() && (c.Network == "" || c.Network == "x")
	var recent []string
	if agentDraft {
		recent = b.recentWriting(c)
	}
	brief := editor.Brief{PublicTopic: p.PublicTopic && method == "generate", Recent: recent, Network: c.Network, Kind: c.Kind, Title: c.Title, Source: c.Source, Summary: c.Target, URL: c.URL, Style: cfg.Style, Feedback: clip(p.Feedback, 1500), Samples: samples, Previous: c.Body}
	if c.Kind == "comment" || c.Kind == "reply" {
		b.enrichReply(&brief, c, cfg)
	}
	a.mu.Unlock()
	if c.Idea != nil {
		brief.Previous = strings.TrimSpace(strings.TrimSuffix(c.Body, c.Idea.URL))
		brief.URL = ""
		brief.Feedback = clip(p.Feedback, 1200) + outreachHint
	}
	var d editor.Draft
	ai := a.writer(cfg)
	if s.Live && cfg.hasWriter() {
		if c.Kind == "post" {
			if err := a.researchPost(ctx, &brief, cfg); err != nil {
				return err
			}
		} else if err := a.researchReply(ctx, cfg, c, &brief); err != nil {
			return err
		}
		c.ResearchKey, c.Findings = brief.ResearchKey, brief.Evidence
		var err error
		d, err = ai.Write(ctx, brief)
		if method == "suggest" {
			c.Referral = a.suggestReferral(ctx, c, brief, cfg, ai, &d, err, nil)
		}
		if err != nil && c.Referral == nil {
			return err
		}
	} else if c.Network == "threads" && p.Feedback == adaptationHint && method == "generate" {
		// Only use the exact text of a short, authored source. Longer drafts
		// need a writer to preserve their meaning rather than a clipped excerpt.
		if !editor.ThreadsValid(c.Target) {
			return errors.New("Connect a writer to adapt a longer draft or write a short version in Studio.")
		}
		d = editor.Draft{Body: c.Target, Reason: "Your original wording fits Threads."}
	} else {
		d = editor.Local(brief)
	}
	c.Body = strings.TrimSpace(d.Body)
	if c.Idea != nil {
		c.Body = strings.TrimSpace(strings.TrimSuffix(c.Body, c.Idea.URL)) + "\n\n" + c.Idea.URL
	}
	var invitation invitationDraft
	if agentDraft && c.Network == "" && c.Kind == "post" && c.Account != "" {
		// Optional tagging may refine a proposed angle before image generation.
		c.Comment = d.Comment
		var adjusted *editor.Draft
		invitation, adjusted, _ = a.tailorInvitation(ctx, c, brief, cfg, ai, true)
		if adjusted != nil {
			d = *adjusted
			c.Body = strings.TrimSpace(d.Body)
		}
	}
	c.Reason = d.Reason
	if c.Kind == "post" && c.Network != "threads" {
		c.Alt = d.Alt
		c.Comment = d.Comment
		if c.URL != "" && d.Comment == "" {
			return errors.New("Choose a public HTTPS source link without credentials or a port.")
		}
		if a.giphyOnly {
			c.awaitGiphy()
		} else if s.Live && cfg.CloudImages && cfg.AIKey != "" {
			var err error
			d.ImagePrompt = adaptiveArtPrompt(d.ImagePrompt, c.ImageCue)
			c.Image, err = ai.Image(ctx, d)
			if err != nil {
				return err
			}
		} else {
			c.Image = art.Render(d.Title, d.Punchline)
			c.Alt = art.Alt(d.Title, d.Punchline)
		}
	}
	if err := c.validate(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || writerIdentity(a.st.Settings) != writerIdentity(cfg) || a.st.Paused || s.Live != a.st.Live || day(a.now()) != c.Day || cfg.Account != a.st.Settings.Account || cfg.XAccount != a.st.Settings.XAccount || c.Network == "threads" && cfg.Threads != a.st.Settings.Threads {
		return ErrStale
	}
	return a.mutate(func(s *State, b *Board) error {
		if err := a.checkEditorialDraft(ctx, p); err != nil {
			return err
		}
		if p.feedProof != "" {
			fp := a.feed.posts[feedKey(p.Network, c.Account, c.URL)]
			if !a.canAnalyzeFeed() || fp == nil || a.feedSignature(fp) != p.feedProof || !a.currentFeedTarget(fp) {
				return ErrStale
			}
		}
		if agentDraft && c.Kind == "comment" && b.replyTier1(c) != brief.Tier1 {
			return ErrStale
		}
		if c.Network == "x" && c.Kind == "comment" && !b.xTargetMatches(c) {
			return ErrStale
		}
		if agentDraft {
			invitation.apply(b, &c, a.now())
			if c.GiphyID != "" && c.Publish != nil && c.needsStill() {
				c.awaitGiphy()
			}
			b.applyReferral(&c, a.now())
		} else {
			for _, other := range b.Cards {
				if c.Network == other.Network && c.Body == other.Body && c.Kind == other.Kind && (c.Network != "x" || c.Kind == "post" || c.URL == other.URL) {
					return errors.New("This draft repeats an existing card. Try another angle.")
				}
			}
			if c.Kind == "post" && b.repeatedPost(c, a.now()) {
				return errors.New("This post is too similar to your published writing. Choose a new angle.")
			}
		}
		if err := b.add(c, a.now()); err != nil {
			return err
		}
		if p.feedProof != "" && c.Network == "x" && c.Source == "X timeline" {
			if b.Last == nil {
				b.Last = map[string]int64{}
			}
			b.Last[c.replyKey()] = a.now().UnixMilli()
		}
		b.log(a.now(), "Draft ready", c.Title, c.URL)
		return nil
	})
}

func (a *Engine) approveLocked(s *State, b *Board, c *Card, now time.Time) error {
	if c.ID != "" && a.revising == c.ID {
		return errors.New("Wait for the revised preview.")
	}
	if s.Paused {
		return errors.New("Resume to approve.")
	}
	if a.giphyOnly {
		if err := b.giphyApproval(*c); err != nil {
			return err
		}
	}
	if err := c.validate(); err != nil {
		return err
	}
	if c.At != 0 && (c.At < now.UnixMilli() || day(time.UnixMilli(c.At)) != day(now)) {
		return errors.New("Choose a future time today or use Send now.")
	}
	if c.Kind == "post" {
		if err := checkMention(b, *c, now); err != nil {
			return err
		}
	}
	if c.Kind == "discussion" {
		if b.discussionFor(*c, now) == nil {
			return ErrStale
		}
		b.discussionDecision(*c, true, now)
		c.Status = "handoff"
		c.Result = "Approved for copy and open. Submit the reply on the original site."
		c.Rev++
		b.log(now, "Reply ready to copy", c.Title, c.URL)
		return nil
	}
	if err := b.guardPackage(*c, now); err != nil {
		return err
	}
	if !s.Live {
		markMention(b, *c, now)
		c.Status = "simulated"
		c.Result = "Simulated only"
		b.log(now, "Simulated approval", c.Title, "")
		return nil
	}
	if err := a.allowed(*c); err != nil {
		return err
	}
	c.Status = "approved"
	c.Approved = now.UnixMilli()
	c.Expires = now.Add(10 * time.Minute).UnixMilli()
	if c.At > now.UnixMilli() {
		c.Expires = c.At + 600000
	}
	c.ApprovedHash = c.hash()
	if c.Scout != nil && c.Scout.Growth && c.Scout.Automatic {
		b.log(now, "Discover · Automatic", c.Title, c.Scout.URL)
	} else {
		b.log(now, "Approved", c.Title, "")
	}
	return nil
}
