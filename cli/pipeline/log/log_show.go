// Copyright 2022 Woodpecker Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package log

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/template"
	"time"

	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/internal"
	crow "codefloe.com/crowci/crow/v7/crow-go/crow"
)

var logShowCmd = &cli.Command{
	Name:      "show",
	Usage:     "show pipeline logs",
	ArgsUsage: "<repo-id|repo-full-name> <pipeline> [step-number|step-name]",
	Action:    logShow,
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:    "follow",
			Aliases: []string{"f"},
			Usage:   "keep printing new log lines until the step (or every step of the pipeline) finishes",
		},
	},
}

// followPollInterval is how often --follow asks the server for new lines.
var followPollInterval = 2 * time.Second

func logShow(ctx context.Context, c *cli.Command) error {
	repoIDOrFullName := c.Args().First()
	client, err := internal.NewClient(ctx, c)
	if err != nil {
		return err
	}
	if len(repoIDOrFullName) == 0 {
		return fmt.Errorf("missing required argument repo-id / repo-full-name")
	}
	repoID, err := internal.ParseRepo(client, repoIDOrFullName)
	if err != nil {
		return fmt.Errorf("invalid repo '%s': %w ", repoIDOrFullName, err)
	}

	pipelineArg := c.Args().Get(1)
	if len(pipelineArg) == 0 {
		return fmt.Errorf("missing required argument pipeline")
	}
	number, err := strconv.ParseInt(pipelineArg, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid pipeline '%s': %w", pipelineArg, err)
	}

	stepArg := c.Args().Get(2) //nolint:mnd
	if len(stepArg) == 0 {
		return pipelineLog(ctx, client, repoID, number, c.Bool("follow"))
	}

	step, err := internal.ParseStep(client, repoID, number, stepArg)
	if err != nil {
		return fmt.Errorf("invalid step '%s': %w", stepArg, err)
	}
	if c.Bool("follow") {
		return followStep(ctx, os.Stdout, client, repoID, number, step)
	}
	return stepLog(client, repoID, number, step)
}

func pipelineLog(ctx context.Context, client crow.Client, repoID, number int64, follow bool) error {
	pipeline, err := client.Pipeline(repoID, number)
	if err != nil {
		return err
	}

	tmpl, err := template.New("_").Parse(tmplPipelineLogs + "\n")
	if err != nil {
		return err
	}

	for _, workflow := range pipeline.Workflows {
		for _, step := range workflow.Children {
			if err := tmpl.Execute(os.Stdout, map[string]any{"workflow": workflow, "step": step}); err != nil {
				return err
			}
			if follow {
				err = followStep(ctx, os.Stdout, client, repoID, number, step.ID)
			} else {
				err = stepLog(client, repoID, number, step.ID)
			}
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func stepLog(client crow.Client, repoID, number, step int64) error {
	logs, err := client.StepLogEntries(repoID, number, step)
	if err != nil {
		return err
	}

	for _, log := range logs {
		fmt.Println(string(log.Data))
	}

	return nil
}

// followStep prints the log of a step as it is written and returns once the
// step has finished and its last lines are printed.
func followStep(ctx context.Context, w io.Writer, client crow.Client, repoID, number, stepID int64) error {
	next := 0
	for {
		pipeline, err := client.Pipeline(repoID, number)
		if err != nil {
			return err
		}
		step := findStep(pipeline, stepID)
		if step == nil {
			return fmt.Errorf("pipeline %d has no step with id %d", number, stepID)
		}

		// Read the state before the log, so a finished step's log is complete.
		if step.State != crow.StatusPending {
			logs, err := client.StepLogEntries(repoID, number, stepID)
			if err != nil {
				return err
			}
			for _, entry := range logs {
				if entry.Line < next {
					continue
				}
				next = entry.Line + 1
				fmt.Fprintln(w, string(entry.Data))
			}
		}
		if isFinished(step.State) {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(followPollInterval):
		}
	}
}

func findStep(pipeline *crow.Pipeline, stepID int64) *crow.Step {
	for _, wf := range pipeline.Workflows {
		for _, step := range wf.Children {
			if step.ID == stepID {
				return step
			}
		}
	}
	return nil
}

func isFinished(state string) bool {
	switch state {
	case crow.StatusPending, crow.StatusRunning, "created":
		return false
	default:
		return true
	}
}

// template for pipeline ps information.
var tmplPipelineLogs = "\x1b[33m{{ .workflow.Name }} > {{ .step.Name }} (#{{ .step.PID }}):\x1b[0m"
