// Circle's local authority. Only the Mac process can change the review ledger.
// The WebKit view and extension never receive service credentials.
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/local/circle/internal/calendar"
	"github.com/local/circle/internal/editor"
	"github.com/local/circle/internal/gmail"
	"github.com/local/circle/internal/siwc"
	"github.com/local/circle/internal/sources"
	"github.com/local/circle/internal/threads"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type DB interface {
	Load(any) error
	Save(any) error
}
type Sender interface{ Send(any) error }
type Object = map[string]any
type Person struct {
	Export                         *exportContact `json:",omitempty"`
	XProfile                       string
	XChecked                       int64
	Following, Follower            bool
	Cadence                        int
	LastTouch                      int64
	Muted                          bool
	LinkedOrigin                   *ContactOrigins
	LastTag                        int64
	ID, Name, Profile, Email, Note string
	Star                           bool
	Checked                        int64
}
type Observation struct {
	Parent                                     string     `json:"parent,omitempty"` // Public parent text on a read-only activity response.
	Details                                    *feedExtra `json:"extra,omitempty"`
	Degree                                     int
	Impressions, Reactions, Comments           *int
	Seen                                       int64
	Public                                     bool
	ID, URL, Author, Profile, Text, Date, Kind string
}
type Entry struct {
	When               int64
	Title, Detail, URL string
}
type Card struct {
	QuestionSignal      string `json:",omitempty"`
	GiphyID, GiphyQuery string `json:",omitempty"`
	GiphyChecked        bool   `json:",omitempty"`
	// Stable link to the confirmed source reply on a standalone post.
	// X threads already include this link in their ordered receipts.
	SourceReceipt string    `json:",omitempty"`
	Referral      *Referral `json:",omitempty"`
	// Public research used for this proposal. Reuse it for Adjust and Studio.
	// Keep older cards byte compatible with their existing approval hash.
	TagResearchKey  string   `json:",omitempty"`
	ResearchKey     string   `json:",omitempty"`
	Findings        []string `json:",omitempty"`
	MentionQuestion string   `json:",omitempty"`
	// Set only on the review projection. False must stay out of stored approval hashes.
	CanRestoreX               bool   `json:",omitempty"`
	CanRetry, RetryNeedsCheck bool   `json:",omitempty"`
	RetryBlocked              string `json:",omitempty"`
	// Budget read-only receipt checks across worker restarts.
	ReceiptChecks int `json:",omitempty"`
	// The retry fingerprint and origin remain in the workspace.
	RetrySeal, RetryFrom string `json:",omitempty"`

	ImageCue                                                                                                                                string           `json:",omitempty"`
	Campaign                                                                                                                                *campaignBinding `json:",omitempty"`
	Scout                                                                                                                                   *scoutBinding    `json:",omitempty"`
	Trip                                                                                                                                    *tripBinding     `json:",omitempty"`
	Memory                                                                                                                                  *memoryBinding   `json:",omitempty"`
	Amplify                                                                                                                                 *amplifyBinding  `json:",omitempty"`
	FormatID                                                                                                                                string           `json:",omitempty"`
	Manual                                                                                                                                  bool             `json:",omitempty"`
	Publish                                                                                                                                 *Publication     `json:",omitempty"`
	Idea                                                                                                                                    *ideaBinding     `json:",omitempty"`
	Thread                                                                                                                                  []string         `json:",omitempty"`
	ThreadReceipts                                                                                                                          []string         `json:",omitempty"`
	ArtRevision                                                                                                                             int              `json:",omitempty"`
	Network                                                                                                                                 string           `json:",omitempty"`
	Profile                                                                                                                                 string
	Created                                                                                                                                 int64
	EvidenceID                                                                                                                              string
	PreviousBody                                                                                                                            string
	PreviousComment                                                                                                                         string
	MentionURL, MentionName                                                                                                                 string
	ID, Day, Kind, Title, Name, Account, Body, Alt, Comment, Reason, URL, Target, Source, Feedback, Status, Result, Permalink, ApprovedHash string
	Rev, Slot                                                                                                                               int
	At, Approved, Expires                                                                                                                   int64
	Image                                                                                                                                   []byte
	Mail                                                                                                                                    *gmail.Message
}
type Board struct {
	FeedPreviews      []feedPreview `json:",omitempty"`
	Review            ReviewPlan
	preparing         bool
	giphyOnly         bool
	Roam              roamLog
	Newsletter        savedEdition
	topicIndex        map[string]topicSnapshot
	LinkedInRun, XRun ProfileRun
	Interview         InterviewLog
	Scout             ScoutLog
	Radar             RadarLog
	Mission           MissionLog
	Research          ResearchLog
	Agent             AgentLog
	Trips             TripLog
	Memory            MemoryLog
	Intel             IntelLog
	Amplify           amplifyLog
	Formats           FormatLog
	Hub               hubLog
	Ideas             ideaLog
	Archive           archiveData
	Agenda            AgendaLog
	Sources           SourcesLog
	Relations         RelationsLog
	Strategy          StrategyLog
	XSamples          string
	XVoice            VoiceLog
	Voice             VoiceLog
	Impact            ImpactLog
	Cards             []Card
	People            []Person
	News              []editor.Story
	Items             []Observation
	History           []Entry
	Samples           string
	Last              map[string]int64
}
type Config struct {
	Reddit                                     sources.RedditAccess
	Threads                                    threadsConfig
	FeedDisabled, FeedQuiet, FeedOffline       bool
	Calendar                                   calendar.Config
	OpenAI                                     siwc.Config
	MonitorMinutes                             int
	XAccount, XInstallation                    string
	XWrite                                     bool
	XPosts                                     int
	AIKey, Account, Installation, Email, Style string
	Gmail                                      gmail.Config
	Write, Auto, CloudImages                   bool
	Posts                                      int
}
type State struct {
	Briefing     briefingOptions
	Telegram     telegramConfig
	Backup       backupConfig
	Reporting    reportDestination
	Version      int
	Live, Paused bool
	Demo, Real   Board
	Settings     Config
}
type Engine struct {
	memes           *giphyWorker
	giphyOnly       bool
	device          editor.Device
	liveLog         liveSessionLog
	maintenance     maintenanceRuntime
	revising        string
	cancelRoam      context.CancelFunc
	overnight       overnightRuntime
	threadsClient   threads.Client
	telegram        telegramRuntime
	backup          backupRuntime
	reporting       reportState
	feed            feedRuntime
	navigator       navigatorState
	publisher       *publishJob
	profileProgress profileProgress
	mediaStage      *mediaUpload
	archive         *archivePreview
	Phone           *phoneSession
	sourceImport    *sourceStage
	astraMu         sync.Mutex
	planMu          sync.RWMutex
	planInference   editor.PlanInference
	mu              sync.Mutex
	db              DB
	st              State
	emit            func(string, any)
	now             func() time.Time
	Link            Sender
	Hello           Reply
	bridgeSession   uint64
	lastProbe       int64
	expectProbe     bool
	awaiting        map[string]chan Reply
	prompts         map[string]chan bool
	busy            map[string]bool
	active          string
}

func id() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func digest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func day(t time.Time) string   { return t.Format("2006-01-02") }
func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

var profileRE = regexp.MustCompile(`^https://www\.linkedin\.com/in/[a-zA-Z0-9._%~-]+/$`)
var postRE = regexp.MustCompile(`^https://www\.linkedin\.com/feed/update/urn:li:activity:[0-9]{6,22}/$`)
var linkRE = regexp.MustCompile(`(?i)(https?://|www\.|\b[a-z0-9-]+\.(?:com|org|io|net|dev|ai|co)\b)`)
var ErrStale = errors.New("This card changed. Review the current version.")

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func (s *State) board() *Board {
	if s.Live {
		return &s.Real
	}
	return &s.Demo
}
func (b *Board) log(t time.Time, title, detail, link string) {
	b.History = append([]Entry{{t.UnixMilli(), title, clip(detail, 400), link}}, b.History...)
	if len(b.History) > 400 {
		b.History = b.History[:400]
	}
}
func (b *Board) card(key string) *Card {
	for i := range b.Cards {
		if b.Cards[i].ID == key {
			return &b.Cards[i]
		}
	}
	return nil
}
func (b *Board) person(name, email, profile string) *Person {
	var slug string
	if profile != "" {
		slug = mentionKey(profile)
	}
	for i := range b.People {
		p := &b.People[i]
		if (email != "" && strings.EqualFold(email, p.Email)) || (profile != "" && (profile == p.Profile || strings.EqualFold(profile, p.Profile) || slug != "" && (strings.Contains(profile, "%") || strings.Contains(p.Profile, "%")) && mentionKey(p.Profile) == slug)) {
			return p
		}
	}
	if name == "" {
		name = email
	}
	b.People = append(b.People, Person{ID: id(), Name: name, Email: email, Profile: profile})
	return &b.People[len(b.People)-1]
}
func (b *Board) add(c Card, t time.Time) error {
	slot, err := b.availableSlot(c, t, b.preparing)
	if err != nil {
		return err
	}
	c.ID = id()
	c.Created = t.UnixMilli()
	c.Rev = 1
	c.Status = "review"
	c.Day = day(t)
	c.Slot = slot
	b.Cards = append(b.Cards, c)
	return nil
}
func (c Card) hash() string {
	c.RetrySeal = "" // settlement evidence, kept independent of the approval
	c.SourceReceipt = ""
	c.Status = ""
	c.Result = ""
	c.Permalink = ""
	c.ThreadReceipts = nil
	c.ApprovedHash = ""
	data, _ := json.Marshal(c)
	return digest(data)
}
func (c Card) validate() error {
	if err := c.validateReferral(); err != nil {
		return err
	}
	if c.Kind == "discussion" {
		return c.validateDiscussion()
	}
	if c.Network == "threads" {
		return c.validateThreads()
	}
	if err := c.validateTrip(); err != nil {
		return err
	}
	if err := c.validateMemory(); err != nil {
		return err
	}
	if err := c.validateAmplify(); err != nil {
		return err
	}
	if c.newMail() {
		if err := gmail.ValidateNew(c.Account, c.Name, c.Title, c.Body); err != nil {
			return err
		}
	}
	if c.Publish != nil {
		if err := c.checkPublication(); err != nil {
			return err
		}
	}
	if err := c.validateIdea(); err != nil {
		return err
	}
	if len(c.Thread) > 0 {
		if c.Network != "x" || c.Kind != "post" || len(c.Thread) > 4 {
			return errors.New("X threads can have up to four additional posts.")
		}
		seen := map[string]bool{c.Body: true}
		for _, v := range c.Thread {
			if seen[v] || !editor.XValid(v) {
				return errors.New("Each X thread entry needs distinct English text within 280 weighted characters and no links or handles.")
			}
			seen[v] = true
		}
	}
	if c.Network == "x" {
		if err := c.validateX(); err != nil {
			return err
		}
	} else if c.Network != "" {
		return errors.New("Unknown destination.")
	} else if c.authorAction() {
		if err := c.validateAuthorAction(); err != nil {
			return err
		}
	}
	body := strings.TrimSpace(c.Body)
	if body == "" || body != c.Body || len([]rune(body)) > 3000 {
		return errors.New("Check the draft length. The limit is 3,000 characters.")
	}
	if err := validateSocialBody(c.Kind, c.socialBody()); err != nil {
		return err
	}
	if c.Kind == "comment" && len([]rune(c.Body)) > 1250 {
		return errors.New("LinkedIn comments must have at most 1,250 characters.")
	}
	if c.Kind == "post" {
		if strings.Contains(c.Comment, "@") {
			return errors.New("Use the mention selector on the post, not the link comment.")
		}
		for _, word := range strings.Fields(c.Comment) {
			if strings.Contains(word, "://") && !validURL(word) {
				return errors.New("Check the HTTPS URL in the comment.")
			}
		}
		if c.giphyPending() {
			if c.Alt != "" || len(c.Image) != 0 || c.Publish != nil {
				return errMedia
			}
		} else if len(c.Image) == 0 && c.Publish == nil && !c.Manual || len(c.Image) > 8<<20 || strings.TrimSpace(c.Alt) == "" || len([]rune(c.Alt)) > 300 {
			return errors.New("The post needs an image up to 8 MB and alt text up to 300 characters.")
		}
		if linkRE.MatchString(c.Body + " " + c.Alt) {
			return errors.New("Move every external link to the author comment.")
		}
		if c.Comment != "" && (!strings.Contains(c.Comment, "https://") || len([]rune(c.Comment)) > 1250) {
			return errors.New("The optional author comment needs an HTTPS link and at most 1,250 characters.")
		}
	}
	return nil
}
func New(db DB, emit func(string, any)) (*Engine, error) {
	a := &Engine{db: db, emit: emit, now: time.Now, awaiting: map[string]chan Reply{}, prompts: map[string]chan bool{}, busy: map[string]bool{}}
	if err := db.Load(&a.st); err != nil {
		return nil, err
	}
	if a.st.Version == 0 {
		a.st = State{Version: 1, Live: true, Demo: demo(a.now()), Settings: Config{Posts: 1, MonitorMinutes: 120}}
	}
	if a.st.Version != 1 {
		return nil, errors.New("This workspace requires a newer Circle build.")
	}
	for _, b := range []*Board{&a.st.Demo, &a.st.Real} {
		b.reconcileVisits(a.now())
		if b.Last == nil {
			b.Last = map[string]int64{}
		}
		for i := range b.Cards {
			c := &b.Cards[i]
			if c.Status == "sending" || c.Status == "linking" {
				c.interruptedDelivery("Interrupted. Circle could not confirm the last attempt.")
				b.log(a.now(), c.Title+" · "+c.Status, c.Result, c.Permalink)
			}
		}
	}
	// Do not change global scheduling, permissions or explicit planner pauses
	// on upgrade. Group the individual planning defaults for the first run.
	a.st.Real.initializeReview()
	if size, ok := db.(interface{ FeedLarge() bool }); ok && size.FeedLarge() {
		a.feed = feedRuntime{loading: true, blocked: true, owners: feedOwners(a.st.Settings), status: "Opening encrypted feed history…"}
	} else {
		a.loadFeed()
	}
	a.trace("circle", "Agent", "", "Circle started", "info", "")
	return a, db.Save(&a.st)
}

func (b *Board) recordChanges(now time.Time) {
	b.expireDiscussions(now)
	b.recordTouches(now)
	b.recordRelations(now)
	b.recordVoice(now)
	b.recordSourceUse(now)
	b.recordImpact(now)
	b.recordStrategy(now)
	b.recordTrips(now)
	b.recordMemory(now)
	b.recordAmplify(now)
	b.recordFormats(now)
	b.recordHub(now)
	b.recordInterview(now)
	b.recordScout(now)
	b.recordRadar(now)
	b.recordMission(now)
	b.recordResearch(now)
	b.recordAgent(now)
}

// Every caller holds mu throughout a change. A write failure rolls back the
// in-memory revision, including intent, before any provider can be invoked.
func (a *Engine) mutate(f func(*State, *Board) error) error {
	before, _ := json.Marshal(a.st)
	wasLive, wasPaused := a.st.Live, a.st.Paused
	previous := make(map[string]string, len(a.st.Real.Cards))
	if wasLive {
		for _, c := range a.st.Real.Cards {
			previous[c.ID] = c.Status
		}
	}
	board := a.st.board()
	board.giphyOnly = a.giphyOnly
	board.preparing = a.busy["daily"] || a.busy["monitor"] || a.busy["roam"]
	err := f(&a.st, board)
	board.preparing = false
	board.giphyOnly = false
	if err == nil {
		now := a.now()
		b := a.st.board()
		b.recordChanges(now)
		err = a.db.Save(&a.st)
	}
	if err != nil {
		a.st = State{}
		_ = json.Unmarshal(before, &a.st)
		return err
	}
	if wasLive != a.st.Live {
		a.liveLog.clear()
		a.liveLog.jobs = nil
		a.liveLog.waiting = nil
		a.trace("circle", "Agent", "", "Personal workspace opened", "info", "")
	} else if wasLive {
		if wasPaused != a.st.Paused {
			action := "Agent resumed"
			if a.st.Paused {
				action = "Agent paused"
			}
			a.trace("circle", "Agent", "", action, "info", "")
		}
		for _, c := range a.st.Real.Cards {
			if prior := previous[c.ID]; prior != c.Status {
				a.logCard(c, prior)
				delete(a.liveLog.waiting, c.ID)
			}
		}
	}
	a.kickGiphy()
	a.changed()
	return nil
}
func (a *Engine) changed() {
	a.pruneDraftChecks()
	a.traceJobsChanged()
	a.syncPublisher()
	a.syncTelegram()
	a.syncReports()
	a.syncFeed()
	a.syncNavigator()
	n := 0
	for _, c := range a.st.board().Cards {
		if c.Status == "review" && c.Day == day(a.now()) || c.needsDeliveryCheck() {
			n++
		}
	}
	a.emit("status", Object{"pending": n, "paused": a.st.Paused})
	a.emit("changed", nil)
}
func (a *Engine) view() Object {
	a.refreshTopics()
	s := a.st
	b := s.board()
	cfg := s.Settings
	cs := []Card{}
	n, posts, xposts := 0, 0, 0
	now := a.now()
	for _, c := range b.Cards {
		if c.Day != day(now) && !c.needsDeliveryCheck() && c.Status != "sending" && c.Status != "linking" {
			continue
		}
		if c.Day == day(now) && c.pool() == generalPool {
			n++
			if c.Kind == "post" {
				if c.Network == "x" {
					xposts++
				} else if c.Network == "" {
					posts++
				}
			}
		}
		canRestore := a.canRestoreXPost(c, now)
		if c.needsDeliveryCheck() && s.Live {
			_, err := a.retryCandidate(c, now)
			c.CanRetry, c.RetryNeedsCheck = err == nil, c.retryNeedsCheck()
			if err != nil {
				c.RetryBlocked = err.Error()
			}
		}
		if c.Status == "retrying" {
			c.Status = "approved"
			c.Result = ""
		}
		c.RetrySeal, c.RetryFrom = "", ""
		c.CanRestoreX = canRestore
		c = c.reviewCopy()
		c.Image = nil
		if c.Publish != nil {
			c.Publish = c.Publish.summary()
		}
		c.Mail = nil
		c.ApprovedHash = ""
		cs = append(cs, c)
	}
	jobs := []string{}
	for k, v := range a.busy {
		if v {
			jobs = append(jobs, k)
		}
	}
	sort.Strings(jobs)
	visibleLast := map[string]int64{}
	for _, k := range []string{"daily", "news", "feed", "gmail", "notifications", "profile", "owner", "own", "x.feed", "x.notifications", "x.own", "x.following", "x.followers", "x.profile"} {
		visibleLast[k] = b.Last[k]
	}
	obj := Object{"Live": s.Live, "Day": day(a.now()), "Paused": s.Paused, "Cards": cs, "Total": n, "Posts": posts, "XPosts": xposts, "XSamples": b.XSamples, "People": b.People, "News": b.News, "History": b.History, "Items": b.Items, "Samples": b.Samples, "Last": visibleLast, "Jobs": jobs}
	obj["Review"] = b.reviewSummary(a.now())
	obj["Revising"] = a.revising
	obj["Memory"] = a.memoryView()
	obj["Intel"] = a.intelView()
	obj["Amplify"] = a.amplifyView()
	obj["Formats"] = a.formatView()
	obj["GiphyOnly"] = a.giphyOnly
	if s.Live && a.memes != nil {
		obj["GiphyRetry"] = a.memes.waiting()
	}
	obj["Impact"] = b.impactReport(a.now(), cfg.Account)
	obj["Ideas"] = a.ideaView()
	obj["Voice"] = b.voiceReport()
	obj["Strategy"] = b.strategyView(a.now())
	obj["Relations"] = b.relationsView(a.now())
	obj["Agenda"] = a.agendaView()
	obj["Sources"] = b.sourcesView(a.now())
	if s.Live && cfg.Reddit.Valid() {
		obj["RedditAccess"] = cfg.Reddit
	}
	obj["Interview"] = a.interviewView()
	obj["Scout"] = a.scoutView()
	obj["Radar"] = a.radarView()
	obj["Mission"] = a.missionView()
	obj["Research"] = a.researchView()
	obj["Agent"] = a.agentView()
	obj["Hub"] = a.hubView(obj)
	if s.Live {
		obj["Backup"] = a.backupView()
		obj["Overnight"] = a.overnightView()
		obj["Roam"] = a.roamView()
		obj["Attention"] = a.maintenanceView()
		obj["Feed"] = a.feedView()
		obj["Telegram"] = a.telegramView()
		obj["Phone"] = a.phoneView()
		obj["Threads"] = a.threadsView()
		obj["Archive"] = b.Archive.Last
		obj["ArchiveInfo"] = b.archiveSummary()
		obj["Astra"] = a.astraView()
	}
	obj["XVoice"] = (&Board{Samples: b.XSamples, Voice: b.XVoice}).voiceReport()
	if s.Live {
		obj["Config"] = Object{"XAccount": cfg.XAccount, "XObserved": a.Hello.XAccount, "XConnected": a.xPaired(), "XWrite": cfg.XWrite, "XPosts": cfg.XPosts, "Account": cfg.Account, "Observed": a.Hello.Account, "Connected": a.paired(), "Email": cfg.Email, "CanSend": cfg.Gmail.CanSend, "ClientID": cfg.Gmail.ClientID, "AI": cfg.hasWriter(), "CanGenerateImages": !a.giphyOnly && cfg.AIKey != "", "MonitorMinutes": cfg.MonitorMinutes, "Style": cfg.Style, "Write": cfg.Write, "Auto": cfg.Auto, "CloudImages": !a.giphyOnly && cfg.CloudImages, "Posts": cfg.Posts, "Version": a.Hello.Version, "Bridge": a.Hello.Installation != ""}
		a.addTabStatus(obj["Config"].(Object))
	}
	return obj
}
func (a *Engine) prune() {
	a.pruneDraftChecks()
	now := a.now()
	if a.mediaStage != nil && a.mediaStage.Expires < now.UnixMilli() {
		a.mediaStage = nil
	}
	if a.archive != nil && now.Sub(a.archive.Started) > 15*time.Minute {
		a.archive = nil
	}
	b := a.st.board()
	if s := &a.st.Real; s.hasExpiredCommunityNews(now) || slices.ContainsFunc(s.Roam.Items, func(x roamItem) bool { return now.Sub(time.UnixMilli(x.Published)) > 48*time.Hour }) {
		_ = a.mutate(func(s *State, _ *Board) error {
			s.Real.dropExpiredCommunityNews(now)
			s.Real.Roam.clean(now)
			return nil
		})
	}
	if day(time.UnixMilli(b.Last["day"])) == day(now) {
		return
	}
	_ = a.mutate(func(s *State, b *Board) error {
		keep := []Card{}
		for _, c := range b.Cards {
			if c.Status == "retrying" && c.Day != day(now) {
				c.cancelRetry()
			}
			if c.Day == day(now) || c.needsDeliveryCheck() || c.Status == "sending" || c.Status == "linking" {
				keep = append(keep, c)
			} else if c.Status == "approved" || c.Status == "review" {
				b.log(now, "Expired at midnight", c.Title, "")
			}
		}
		b.Cards = keep
		b.Last["day"] = now.UnixMilli()
		b.Roam.clean(now)
		if !s.Live && len(b.Cards) == 0 {
			s.Demo = demo(now)
		}
		return nil
	})
}
func (a *Engine) Notify() { a.mu.Lock(); defer a.mu.Unlock(); a.changed() }
