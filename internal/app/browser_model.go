package app

import (
	"context"
	"github.com/local/circle/internal/editor"
)

type browserModel interface {
	Navigate(context.Context, editor.NavPage) (editor.NavDecision, error)
	PlanPublish(context.Context, editor.PublishPage) (editor.PublishDecision, error)
}

// A paired Mac may advertise local inference for this connection only.
// Never switch an already selected writer to a different billing route.
func (a *Engine) SetDevice(d editor.Device) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.device = d
	a.syncNavigator()
}

// SetPlanInference binds the user's logged-in Mac account to this workspace
// connection. The callback carries prompts only. It never carries an OAuth
// access or refresh token.
func (a *Engine) SetPlanInference(infer editor.PlanInference) {
	a.planMu.Lock()
	a.planInference = infer
	a.planMu.Unlock()
	if infer == nil {
		return
	}
	// A direct subscription-sharing rejection is scoped to the remote route.
	// A connected Mac Codex account is an independent, user-authorized plan
	// route, so clear that stale route block when it becomes available.
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st.Settings.OpenAI.Mode == "plan" && a.st.Settings.OpenAI.Blocked != "" {
		_ = a.mutate(func(s *State, _ *Board) error { s.Settings.OpenAI.Blocked = ""; return nil })
	}
}

func (a *Engine) planInfer() editor.PlanInference {
	a.planMu.RLock()
	defer a.planMu.RUnlock()
	return a.planInference
}
func (a *Engine) localBrowser() bool {
	return a.device != nil && !a.st.Settings.hasWriter() && a.st.Settings.OpenAI.Mode == ""
}
func (a *Engine) browserModel() browserModel {
	if a.localBrowser() {
		return a.device
	}
	return a.writer(a.st.Settings)
}
