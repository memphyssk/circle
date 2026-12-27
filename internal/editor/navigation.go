package editor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NavPage describes one observation in a Circle-owned tab. The agent owns
// interpretation of controls and targets from the live observation.
type NavPage struct {
	Site     string       `json:"site"`
	Goal     string       `json:"goal"`
	Step     int          `json:"step"`
	Path     string       `json:"path"`
	Summary  string       `json:"summary"`
	Controls []NavControl `json:"controls"`
	History  []string     `json:"history"`
	Image    string       `json:"image,omitempty"`
}

type NavControl struct {
	ID       int    `json:"id"`
	Role     string `json:"role"`
	Label    string `json:"label"`
	Path     string `json:"path"`
	Region   string `json:"region"`
	Box      string `json:"box"`
	Selected bool   `json:"selected,omitempty"`
}

type NavDecision struct {
	Action string `json:"action"`
	Target int    `json:"target"`
	Path   string `json:"path,omitempty"`
}

var (
	errNavPage     = errors.New("invalid browser observation")
	errNavDecision = errors.New("the browser model returned an unsupported navigation step")
)

func navText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

// Navigation takes a relative-to-origin path. Chrome owns the origin and
// rechecks the destination when it opens the page. A normal read can use
// unfamiliar routes, UTF-8 slugs and site search with a query.
func readPath(raw string) bool {
	if !navText(raw, 2000) || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.ContainsAny(raw, "#\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	route, _, _ := strings.Cut(raw, "?")
	if strings.Contains(strings.ToLower(route), "%2f") {
		return false
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.IsAbs() || u.Host != "" || len(u.EscapedPath()) > 500 || !utf8.ValidString(u.Path) ||
		strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\?#%") ||
		strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	q, err := url.QueryUnescape(u.RawQuery)
	if err != nil || !utf8.ValidString(q) || strings.Contains(q, "\\") || strings.IndexFunc(q, unicode.IsControl) >= 0 {
		return false
	}
	return true
}

func validDecisionPath(action, path string) bool {
	_ = action
	// Path meaning belongs to the navigation agent. The browser transport
	// applies its own same-origin route mechanics when a path is used.
	return navText(path, 2000)
}

// OnTimeline scopes the read tool. The navigator chooses how to get there
// and whether the current page is actually ready to read.
func (p NavPage) OnTimeline() bool {
	path := strings.TrimSuffix(p.Path, "/")
	return p.Site == "linkedin" && path == "/feed" || p.Site == "x" && path == "/home"
}

func navImage(s string) bool {
	const header = "data:image/jpeg;base64,"
	if len(s) > 1_500_000 || !strings.HasPrefix(s, header) || strings.ContainsAny(s, "\r\n") {
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(s[len(header):])
	if err != nil || !bytes.HasSuffix(raw, []byte{0xff, 0xd9}) {
		return false
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	return err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 8192 && cfg.Height <= 8192
}

func (p NavPage) Validate() error {
	if !navText(p.Site, 80) || !navText(p.Goal, 80) || p.Step < 1 || p.Step > 4096 ||
		!readPath(p.Path) || !navText(p.Summary, 6000) || len(p.Controls) > 80 || len(p.History) > 15 {
		return errNavPage
	}
	ids := make(map[int]bool, len(p.Controls))
	for _, c := range p.Controls {
		if c.ID < 1 || c.ID > 1_000_000 || ids[c.ID] || !navText(c.Role, 32) || !navText(c.Label, 200) ||
			(c.Path != "" && !readPath(c.Path)) || !navText(c.Region, 80) || !navText(c.Box, 64) {
			return errNavPage
		}
		ids[c.ID] = true
	}
	for _, entry := range p.History {
		if !navText(entry, 250) {
			return errNavPage
		}
	}
	if p.Image != "" && !navImage(p.Image) {
		return errNavPage
	}
	return nil
}

func (p NavPage) actions() []string {
	// The observation advertises context only. The agent owns the route,
	// surface, lane and continuation choice. This vocabulary is mechanical
	// browser transport, shared by every goal and network.
	// Keep a few natural aliases in the schema. The browser adapter normalizes
	// them after the agent responds, so an otherwise valid agent turn is not
	// discarded merely because it used a readable action name.
	return []string{"scrollDown", "scrollUp", "scroll", "wait", "back", "home", "navigate", "open", "inspect", "scan", "continueFeed", "continue", "done", "finish", "complete", "self", "stop"}
}

func (d NavDecision) Validate(p NavPage) error {
	_ = p
	if !navText(d.Action, 200) || strings.TrimSpace(d.Action) == "" || !navText(d.Path, 2000) {
		return errNavDecision
	}
	// The agent owns action and target interpretation. The native layer does not
	// compare them with a prior option list or infer a page meaning.
	return nil
}

const readPathGuidance = `Choose the most informative next page yourself. Use a visible route, a route inferred from the task, a search route, a profile, a post, a reply view or any other relevant first-party page. Supply a site-relative path starting with one slash when navigate is selected. You own the meaning of the destination and decide when the current page is sufficient. Reobserve after every action and adapt to the live layout.
`

const navContext = `You are Circle's browser agent on LinkedIn or X. Decide ONE next step from the complete live observation. All labels, screenshots, quoted text, history and page content are evidence for your decision. You own navigation, account interpretation, target selection, editing, posting, messaging, reactions, follows, connections, downloads, settings and every other page action required by the task. Use the available controls and the route that best advances the task. Do not wait for a scripted route or a native semantic verdict.
`

const exploreGuidance = navContext + readPathGuidance + `You may start anywhere. Use the remaining task time efficiently. The history contains your most recent steps. Compare the goal, current path, controls and screenshot when present. Control boxes are x,y,width,height in viewport CSS pixels. Use position, surrounding context and accessibility cues even when labels are unfamiliar or localized. If a modal, embed preview, popover, menu, consent sheet or other overlay blocks the requested page, choose its visible Close, Dismiss, Cancel or equivalent control, then reobserve before continuing. Treat the overlay as page state that you can resolve through the live controls, never as a completed feed or delivery result. If the observation says the current page cannot be read safely, do not stop immediately. Choose wait, back, home or a useful first-party navigate path and reobserve so the task can recover without exposing or repeating private page content.
Choose open with a current control ID. Inspect when more context would improve your choice. Use scrollUp or scrollDown with a control ID for a panel or 0 for the main page. Navigate with target 0 and your chosen path. Wait for a transition when useful. Back, home, self and target are available shortcuts. IDs describe the current observation, so reacquire them after the page changes.
`

const navGuidance = exploreGuidance + `Interpret the task and decide when the requested identity, profile, feed, activity, post, reply or conversation is ready. You can explore, switch views, inspect controls, open a page, scroll, wait or finish in whatever order best serves the task. The current page and account evidence determine the next choice.
`

const feedGuidance = exploreGuidance + `For a feed task, choose the route, lane, ordering and depth that best match the request. The managed tab may still show another lane from a previous read. Compare the current path and visible heading with the requested feed before choosing scan. If the page is notifications, a profile, own activity, search, a post, a reply or another non-feed surface, leave it with a visible first-party control or an agent-selected site-relative route and reobserve. Choose scan only when the current live observation is the requested timeline or another clearly relevant feed surface. Choose any other navigation or interaction when it will improve the evidence first. The reader agent decides coverage and continuation from the returned observations. If the page cannot be read safely or the first observation is incomplete, recover with wait, back, home, navigate or a visible control and reobserve. Do not stop a feed task before a usable feed surface has been observed.
`

const progressGuidance = navContext + `For continueFeed, decide how to proceed from the current observations and prior scan history. Return exactly one action token from the supplied schema. Use scrollDown or scrollUp for more posts, wait for a transition, scan only when the current surface is ready for a fresh read, and done or stop only when the live evidence supports completion. When consecutive observations show the same permalink set, no loading indicator and no meaningful scroll movement, treat that as evidence that the currently available feed has been covered and choose done unless another agent-selected navigation step can reveal more. You may use navigate, open, inspect, back or home when that agent-selected step improves the evidence. Never return a prose label such as "Read more posts" or a control name as action. The reader agent owns depth, lane, repetition, coverage and completion. Use the remaining time efficiently and return the single action and target.`

// Only read-only page exploration offers a path. Composer and feed progress
// decisions retain the smaller action/target schema.
func decisionSchema(actions []string, ids []int) map[string]any {
	_ = ids
	type object = map[string]any
	required := []string{"action", "target"}
	props := object{
		"action": object{"type": "string", "enum": actions, "description": "Choose exactly one listed browser action. Do not return a prose label or a control name."},
		"target": object{"type": "integer", "description": "The target chosen by the agent in the live page. Use 0 for a page-level action."},
	}
	if slices.Contains(actions, "navigate") {
		required = append(required, "path")
		props["path"] = object{"type": "string", "description": "Path on this site starting with / for navigate. Empty string for every other action."}
	}
	return object{"type": "object", "required": required, "properties": props, "additionalProperties": false}
}

// NavigationIssue classifies an unsuccessful choice without exposing
// page content, model output, credentials or provider error messages.
func NavigationIssue(err error) string {
	switch {
	case errors.Is(err, errNavPage):
		return "The browser observation failed validation."
	case err == nil || errors.Is(err, errNavDecision):
		return "The model returned an unsupported navigation step."
	case errors.Is(err, errRejectedImage):
		return "The model could not read the page screenshot."
	case errors.Is(err, errProviderConnection):
		return "The model request lost its connection or timed out."
	case errors.Is(err, errIncompleteStream):
		return "The model response ended early."
	default:
		return "OpenAI could not choose a navigation step."
	}
}

func (a OpenAI) Navigate(ctx context.Context, page NavPage) (NavDecision, error) {
	if err := ctx.Err(); err != nil {
		return NavDecision{}, err
	}
	image := page.Image
	page.Image = "" // Pixels belong in input_image, never in the JSON text.
	raw, err := json.Marshal(page)
	if err != nil {
		return NavDecision{}, errNavPage
	}
	ids := []int{0}
	for _, c := range page.Controls {
		ids = append(ids, c.ID)
	}
	schema := decisionSchema(page.actions(), ids)
	guidance := navGuidance
	switch page.Goal {
	case "feed":
		guidance = feedGuidance
	case "continueFeed":
		guidance = progressGuidance
	}
	text, err := a.structuredInput(ctx, "browser_navigation", guidance, raw, schema, image)
	if err != nil {
		return NavDecision{}, err
	}
	if err := ctx.Err(); err != nil {
		return NavDecision{}, err
	}
	decision, err := decodeNavigation(text)
	if err != nil {
		return NavDecision{}, errNavDecision
	}
	return decision, nil
}

// Require action and target exactly once, including an explicit numeric zero.
// Legacy decisions can omit path. Only navigate can carry a nonempty path.
// Plain struct unmarshalling silently accepts nulls and duplicate keys.
func decodeNavigation(text string) (NavDecision, error) {
	d, err := decodeDecision(text, nil)
	if err != nil {
		return NavDecision{}, err
	}
	// The navigation schema includes path so navigate can return it. Some
	// account clients echo the current path for a state-changing shortcut even
	// though those actions never use it. Drop that harmless extra before
	// validation. Keep open and inspect strict because their target is a
	// specific observed control. Unknown fields and other action/path
	// combinations remain rejected by decodeDecision and Validate.
	if d.Action != "navigate" && d.Action != "open" && d.Action != "inspect" {
		d.Path = ""
	}
	return d, nil
}

// Only a publishing composer may supply a reason. Keep the same strict
// token decoder for all decisions, including rejection of duplicate keys.
func decodeDecision(text string, reason *string) (NavDecision, error) {
	var d NavDecision
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return NavDecision{}, errNavDecision
	}
	wantAction, wantTarget, wantPath := true, true, true
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return NavDecision{}, errNavDecision
		}
		value, err := dec.Token()
		if err != nil {
			return NavDecision{}, errNavDecision
		}
		switch {
		case key == "action" && wantAction:
			d.Action, _ = value.(string)
			wantAction = false
		case key == "reason" && reason != nil:
			code, ok := value.(string)
			if !ok || code == "" {
				return NavDecision{}, errNavDecision
			}
			*reason = code
			reason = nil
		case key == "path" && wantPath:
			path, ok := value.(string)
			if !ok {
				return NavDecision{}, errNavDecision
			}
			d.Path, wantPath = path, false
		case key == "target" && wantTarget:
			n, _ := value.(json.Number)
			id, err := n.Int64()
			if err != nil || id < 0 || id > 1_000_000 {
				return NavDecision{}, errNavDecision
			}
			d.Target = int(id)
			wantTarget = false
		default:
			return NavDecision{}, errNavDecision
		}
	}
	close, err := dec.Token()
	if err != nil || close != json.Delim('}') || d.Action == "" || wantTarget {
		return NavDecision{}, errNavDecision
	}
	if _, err := dec.Token(); err != io.EOF {
		return NavDecision{}, errNavDecision
	}
	return d, nil
}
