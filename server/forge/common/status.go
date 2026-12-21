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

package common

import (
	"bytes"
	"fmt"
	"net/http"
	"text/template"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/applink"
	"codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
)

// StatusError returns the error of a commit status the forge answered with the
// HTTP status code. It marks the error as types.ErrStatusRefused if the code
// says that the user cannot write to the repository (403) or cannot see it
// (404). Every other failure, such as an expired token, a state the forge does
// not accept or a forge that is down, says nothing about the user's access.
func StatusError(code int, err error) error {
	if err != nil && (code == http.StatusForbidden || code == http.StatusNotFound) {
		return &types.ErrStatusRefused{Err: err}
	}
	return err
}

func GetPipelineStatusContext(repo *model.Repo, pipeline *model.Pipeline, workflow *model.Workflow) string {
	event := string(pipeline.Event)
	switch pipeline.Event {
	case model.EventPull, model.EventPullClosed, model.EventPullMerged, model.EventPullEdited:
		event = "pr"
	}

	tmpl, err := template.New("context").Parse(server.Config.Server.StatusContextFormat)
	if err != nil {
		log.Error().Err(err).Msg("could not create status from template")
		return ""
	}
	var ctx bytes.Buffer
	err = tmpl.Execute(&ctx, map[string]any{
		"context":  server.Config.Server.StatusContext,
		"event":    event,
		"workflow": workflow.Name,
		"owner":    repo.Owner,
		"repo":     repo.Name,
		"axis_id":  workflow.AxisID,
	})
	if err != nil {
		log.Error().Err(err).Msg("could not create status context")
		return ""
	}

	return ctx.String()
}

// GetWorkflowStatusDescription returns the description of a workflow's commit
// status.
func GetWorkflowStatusDescription(pipeline *model.Pipeline, workflow *model.Workflow) string {
	if withoutPipeline(pipeline) {
		return "No workflow applies to this pull request"
	}
	return GetPipelineStatusDescription(workflow.State)
}

// withoutPipeline reports whether a status has no stored pipeline behind it,
// such as the one for a pull request that runs no workflow.
func withoutPipeline(pipeline *model.Pipeline) bool {
	return pipeline.Number == 0
}

// GetPipelineStatusDescription is a helper function that generates a description
// message for the current pipeline status.
func GetPipelineStatusDescription(status model.StatusValue) string {
	switch status {
	case model.StatusPending:
		return "Pipeline is pending"
	case model.StatusRunning:
		return "Pipeline is running"
	case model.StatusSuccess:
		return "Pipeline was successful"
	case model.StatusFailure, model.StatusError:
		return "Pipeline failed"
	case model.StatusKilled:
		return "Pipeline was canceled"
	case model.StatusBlocked:
		return "Pipeline is pending approval"
	case model.StatusDeclined:
		return "Pipeline was rejected"
	default:
		return "unknown status"
	}
}

// GetPipelineStatusURL returns the UI link a forge status points at, wrapped
// as an app link when they are enabled.
func GetPipelineStatusURL(repo *model.Repo, pipeline *model.Pipeline, workflow *model.Workflow) string {
	return applink.Wrap(server.Config.Server.AppLinkBase, pipelineStatusURL(repo, pipeline, workflow))
}

func pipelineStatusURL(repo *model.Repo, pipeline *model.Pipeline, workflow *model.Workflow) string {
	// A status without a stored pipeline links to the repository.
	if withoutPipeline(pipeline) {
		return fmt.Sprintf("%s/repos/%d", server.Config.Server.Host, repo.ID)
	}
	if workflow == nil {
		return fmt.Sprintf("%s/repos/%d/pipeline/%d", server.Config.Server.Host, repo.ID, pipeline.Number)
	}

	return fmt.Sprintf("%s/repos/%d/pipeline/%d/%d", server.Config.Server.Host, repo.ID, pipeline.Number, workflow.PID)
}
