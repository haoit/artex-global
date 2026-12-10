package agent

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

// planningWait is a planner's declaration that no ready/running work remains
// because every remaining useful step depends on specific existing prerequisite
// nodes (delayed/paused/blocked intents, or confirmed blocked facts with
// evidence and a revisit_condition). It records a wait only, never completion.
type planningWait struct {
	IDs    []int64 `json:"prerequisite_ids"`
	Reason string  `json:"reason"`
}

// planningOutcome carries the wait a planner round declared via report_planning_wait
// so the engine's round-outcome recorder can validate and persist it. Nil = no
// engine recorder wired; the tool still validates and reports the wait.
type planningOutcome struct {
	mu   sync.Mutex
	wait *planningWait
}

func (o *planningOutcome) set(w planningWait) { o.mu.Lock(); defer o.mu.Unlock(); o.wait = &w }
func (o *planningOutcome) get() *planningWait { o.mu.Lock(); defer o.mu.Unlock(); return o.wait }

func (t *ToolSet) reportPlanningWait() actool.CoreTool {
	return t.writeExpTool("report_planning_wait", "When no ready or running work remains, report why ALL remaining useful steps depend on specific existing prerequisites. Cite same-task delayed/paused/blocked intents, or confirmed blocked facts with evidence and revisit_condition. This records a wait only, never goal completion; ordinary prose is insufficient.", obj(map[string]any{
		"prerequisite_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "minItems": 1, "maxItems": 32},
		"reason":           str("Explain which unmet goal needs each cited prerequisite and why no independent authorized step can run now."),
	}, "prerequisite_ids", "reason"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
		var w planningWait
		if err := json.Unmarshal(in, &w); err != nil {
			return actool.Errorf("invalid waiting declaration"), nil
		}
		if _, err := t.ts.ValidatePlanningWait(ctx, w.IDs, w.Reason, time.Now()); err != nil {
			return actool.Errorf(err.Error()), nil
		}
		if t.planningOutcome != nil {
			t.planningOutcome.set(w)
		}
		return actool.Text("Prerequisites validated. Waiting will be rechecked when this round ends; the task remains unfinished."), nil
	})
}
