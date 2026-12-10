package agent

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// TaskBrief is a compact coordination snapshot giving a worker immediate visibility
// into active goals, live intents and their worker holders, open hypotheses, and the
// latest 5 facts/findings — eliminating turns spent reading peer worker traces just
// to coordinate.
//
// NOTE (fork adaptation): upstream also carries host mutation lease_status and a
// capabilities_held/capabilities_required pair. This fork has no stateful-guard /
// lease infrastructure and capability.go is not ported here, so both the lease block
// and the capabilityOverview block are dropped. See taskBriefData below.
type TaskBrief struct {
	ActiveGoals           []map[string]any `json:"active_goals"`
	OpenAndRunningIntents []map[string]any `json:"open_and_running_intents"`
	OpenHypotheses        []map[string]any `json:"open_hypotheses"`
	LastFacts             []map[string]any `json:"last_facts"`
	LastFindings          []map[string]any `json:"last_findings"`
}

const taskBriefRecentCap = 5

func (t *ToolSet) taskBriefData(ctx context.Context) TaskBrief {
	_ = ctx // ctx retained for signature parity; lease/stateful lookups dropped in this fork.
	brief := TaskBrief{
		ActiveGoals:           []map[string]any{},
		OpenAndRunningIntents: []map[string]any{},
		OpenHypotheses:        []map[string]any{},
		LastFacts:             []map[string]any{},
		LastFindings:          []map[string]any{},
	}

	if t.ts == nil {
		return brief
	}

	if goals, err := t.ts.ListByKind(db.KindGoal, 50); err == nil {
		for _, g := range goals {
			if g.State == "met" {
				continue
			}
			var p map[string]any
			_ = json.Unmarshal(g.Payload, &p)
			txt, _ := p["text"].(string)
			txt = strings.TrimSpace(txt)
			if txt == "" {
				continue
			}
			brief.ActiveGoals = append(brief.ActiveGoals, map[string]any{
				"id":      g.ID,
				"state":   g.State,
				"summary": truncOutput(txt, 160),
			})
		}
	}

	if intents, err := t.ts.ListByKind(db.KindIntent, 100); err == nil {
		for _, in := range intents {
			if in.State != "open" && in.State != "running" && in.State != "paused" {
				continue
			}
			var p map[string]any
			_ = json.Unmarshal(in.Payload, &p)
			summ, _ := p["summary"].(string)
			entry := map[string]any{
				"id":      in.ID,
				"state":   in.State,
				"summary": truncOutput(strings.TrimSpace(summ), 160),
			}
			if in.Owner != "" {
				entry["holder"] = in.Owner
			}
			brief.OpenAndRunningIntents = append(brief.OpenAndRunningIntents, entry)
		}
	}

	if openHyp, _ := t.hypothesisOverview(); len(openHyp) > 0 {
		brief.OpenHypotheses = openHyp
	}

	// capabilityOverview dropped: capability.go is not present in this fork.

	if facts, err := t.ts.ListByKind(db.KindFact, 100); err == nil {
		for _, f := range facts {
			if len(brief.LastFacts) >= taskBriefRecentCap {
				break
			}
			if _, ok := isHypothesisNode(f); ok {
				continue
			}
			// isCapabilityNode filter dropped: capability.go not present in this fork.
			cf := compactFact(f)
			summ, _ := cf["summary"].(string)
			brief.LastFacts = append(brief.LastFacts, map[string]any{
				"id":      f.ID,
				"summary": truncOutput(strings.TrimSpace(summ), 160),
			})
		}
	}

	if findings, err := t.ts.ListByKind(db.KindFinding, 25); err == nil {
		for _, fd := range findings {
			if len(brief.LastFindings) >= taskBriefRecentCap {
				break
			}
			var fp map[string]any
			_ = json.Unmarshal(fd.Payload, &fp)
			summ, _ := fp["summary"].(string)
			brief.LastFindings = append(brief.LastFindings, map[string]any{
				"id":      fd.ID,
				"summary": truncOutput(strings.TrimSpace(summ), 160),
			})
		}
	}

	return brief
}

// renderWorkerTaskBrief emits the brief as plain labeled text appended to the worker's
// situational overview.
//
// NOTE (fork adaptation): upstream signature is renderWorkerTaskBrief(brief, env) and
// wraps agent/target-derived summaries inside the data envelope. This fork has no
// data-envelope infrastructure, so the env param is dropped and every section renders
// as plain text (matching renderWorkerGraphOverview / the lessons/coverage blocks).
func renderWorkerTaskBrief(brief TaskBrief) string {
	data := map[string]any{
		"active_goals":             brief.ActiveGoals,
		"open_and_running_intents": brief.OpenAndRunningIntents,
		"open_hypotheses":          brief.OpenHypotheses,
		"last_facts":               brief.LastFacts,
		"last_findings":            brief.LastFindings,
	}
	b, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return "\n\n[task_brief (live coordination summary — avoid reading peer traces unless debugging)]:\n" +
		string(b)
}

func (t *ToolSet) taskBriefTool() actool.CoreTool {
	return readTool("task_brief",
		"Read a compact task coordination summary: active goals, open/running intents and holders, open hypotheses, and the latest 5 facts and findings with ids and one-line summaries. Use this instead of reading peer worker traces to coordinate.",
		obj(map[string]any{}),
		func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
			return jsonResult(t.taskBriefData(ctx))
		})
}
