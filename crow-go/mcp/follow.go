// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"codefloe.com/crowci/crow/v7/crow-go/crow"
)

const (
	defaultFollowWait = time.Minute
	maxFollowWait     = 5 * time.Minute
)

type followInput struct {
	TargetInput
	Step           string `json:"step,omitempty" jsonschema:"step PID or name; defaults to the first running step, else the first failed step"`
	Cursor         int    `json:"cursor,omitempty" jsonschema:"line number to continue from, as returned by the previous call (default 0, the start of the log)"`
	Limit          int    `json:"limit,omitempty" jsonschema:"maximum number of lines to return (default 200, max 500); when more are new, the oldest are skipped"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for new output (default 60, max 300)"`
}

// pickFollowStep selects a step by PID or name; without a selector it prefers
// the first running step, then falls back to PickStep.
func pickFollowStep(p *crow.Pipeline, selector string) (*crow.Step, error) {
	if selector == "" {
		for _, wf := range currentWorkflows(p) {
			for _, s := range wf.Children {
				if s.State == crow.StatusRunning {
					return s, nil
				}
			}
		}
	}
	return PickStep(p, selector)
}

func findStep(p *crow.Pipeline, id int64) *crow.Step {
	for _, wf := range p.Workflows {
		for _, s := range wf.Children {
			if s.ID == id {
				return s
			}
		}
	}
	return nil
}

// followStepLogs returns the log lines of a step from a cursor on. It waits
// until there is new output, the step finishes, or the timeout passes, so an
// agent can follow a running step with repeated calls.
func (t *tools) followStepLogs(ctx context.Context, _ *mcp.CallToolRequest, in followInput) (*mcp.CallToolResult, any, error) {
	wait := defaultFollowWait
	if in.TimeoutSeconds > 0 {
		wait = time.Duration(in.TimeoutSeconds) * time.Second
	}
	wait = min(wait, maxFollowWait, t.opt.MaxWait)
	deadline := time.Now().Add(wait)
	cursor := max(in.Cursor, 0)

	res, err := t.resolve(ctx, in.TargetInput)
	if err != nil {
		return nil, nil, err
	}
	if len(res.Pipelines) == 0 {
		return text(noPipelines(res)), nil, nil
	}
	p := res.Pipelines[0]

	selector := in.Step
	if res.StepPID > 0 {
		selector = fmt.Sprint(res.StepPID)
	}
	step, err := pickFollowStep(p, selector)
	if err != nil {
		return nil, nil, err
	}

	for {
		var entries []*crow.LogEntry
		// A pending step has no log yet.
		if step.State != crow.StatusPending {
			if entries, err = res.Client.StepLogEntries(res.Repo.ID, p.Number, step.ID); err != nil {
				return nil, nil, fmt.Errorf("get logs of step %q: %w", step.Name, err)
			}
		}
		next := nextCursor(entries, cursor)
		finished := isDone(step.State)
		hasOutput := len(outputLines(entries, cursor)) > 0

		if hasOutput || finished || !sleepUntil(ctx, deadline, t.opt.PollInterval) {
			return text(formatFollow(res, p, step, entries, cursor, next, in.Limit, finished, hasOutput, wait)), nil, nil
		}

		fresh, err := res.Client.Pipeline(res.Repo.ID, p.Number)
		if err != nil {
			return nil, nil, fmt.Errorf("get pipeline %d: %w", p.Number, err)
		}
		if s := findStep(fresh, step.ID); s != nil {
			p, step = fresh, s
		}
	}
}

func formatFollow(res *Resolved, p *crow.Pipeline, step *crow.Step, entries []*crow.LogEntry, cursor, next, limit int, finished, hasOutput bool, wait time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "pipeline #%d step %s (%s) %s\n", p.Number, stepLabel(p, step), step.State, res.Link(p, step.PID))
	if hasOutput {
		b.WriteString(FormatLogFrom(stepLabel(p, step), entries, cursor, limit))
	}
	switch {
	case finished:
		fmt.Fprintf(&b, "step finished: %s", step.State)
		if isFailed(step.State) {
			fmt.Fprintf(&b, " exit %d", step.ExitCode)
		}
		if step.Error != "" {
			b.WriteString(": " + clean(step.Error))
		}
		b.WriteString("\n")
	case !hasOutput:
		fmt.Fprintf(&b, "no new output after %s; step is still %s\n", wait, step.State)
	}
	fmt.Fprintf(&b, "cursor: %d\n", next)
	if !finished {
		fmt.Fprintf(&b, "call follow_step_logs again with cursor=%d and step=%d to continue\n", next, step.PID)
	}
	return b.String()
}
