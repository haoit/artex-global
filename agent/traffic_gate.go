package agent

import (
	"context"
	"sync"
)

// SetFindingTrafficBindingEnabled installs (or, with nil, removes) the finding
// traffic-binding gate hook. It assigns the package-level FindingTrafficBindingEnabled
// var (see agent/finding_workflow.go), so existing readers are unaffected. A nil
// hook disables binding. Guarded is unnecessary: the var is set once at assembly.
func SetFindingTrafficBindingEnabled(f func() bool) {
	FindingTrafficBindingEnabled = f
}

// The traffic-capture gate reports whether the server's global traffic capture
// switch is on. It is the opt-in gate for prove_goal's traffic-proof finding
// verification: a missing (nil) hook means OFF, and prove_goal then behaves
// exactly as before this feature. Guarded by a lock so an already-running
// session cannot keep the old value after the operator toggles it.
var (
	trafficCaptureMu   sync.RWMutex
	trafficCaptureHook func() bool
)

// SetTrafficCaptureEnabled installs (or, with nil, removes) the hook that
// reports whether the server's global traffic capture switch is currently on.
func SetTrafficCaptureEnabled(f func() bool) {
	trafficCaptureMu.Lock()
	trafficCaptureHook = f
	trafficCaptureMu.Unlock()
}

// TrafficCaptureEnabled returns the current hook, or nil when none is set.
func TrafficCaptureEnabled() func() bool {
	trafficCaptureMu.RLock()
	defer trafficCaptureMu.RUnlock()
	return trafficCaptureHook
}

// trafficCaptureExplicitlyOff reports whether a hook is installed AND reports
// off (false). A missing hook is not "explicitly off" (the feature is simply
// not wired). Kept for parity with upstream; callers that want "gate ON" should
// instead test `f := TrafficCaptureEnabled(); f != nil && f()`.
func trafficCaptureExplicitlyOff() bool {
	f := TrafficCaptureEnabled()
	return f != nil && !f()
}

// SetTrafficProofChecker wires a live capture-store verifier used by prove_goal
// when checking a finding's bound traffic_ref. Returning an error fails closed.
// The checker is threaded into each per-run ToolSet.
func (w *Worker) SetTrafficProofChecker(fn func(ctx context.Context, trafficID string) (bool, error)) {
	w.trafficProofChecker = fn
}

// SetTrafficProofChecker — see Worker.SetTrafficProofChecker.
func (p *Planner) SetTrafficProofChecker(fn func(ctx context.Context, trafficID string) (bool, error)) {
	p.trafficProofChecker = fn
}

// SetTrafficProofChecker — see Worker.SetTrafficProofChecker.
func (m *MainAgent) SetTrafficProofChecker(fn func(ctx context.Context, trafficID string) (bool, error)) {
	m.trafficProofChecker = fn
}
