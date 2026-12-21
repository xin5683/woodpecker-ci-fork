// Copyright 2026 Crow Authors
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

package pipeline

import (
	"context"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
)

// SkippedWorkflowName is the workflow name of the commit status that reports a
// pull request no workflow runs for.
const SkippedWorkflowName = "skipped"

// reportSkippedPull sends a successful commit status for a pull request that
// runs no workflow, so that a branch protection rule which requires Crow's
// statuses does not wait for one forever.
//
// It only reports when the repository asks for it, and never for a pipeline
// that waits for approval: the configuration comes from the pull request, so
// its author could otherwise filter out every workflow to pass the check.
func reportSkippedPull(ctx context.Context, _forge forge.Forge, user *model.User, repo *model.Repo, pipeline *model.Pipeline) {
	if !repo.SkippedPRStatus || pipeline.Event != model.EventPull || pipeline.Status == model.StatusBlocked {
		return
	}

	// The pipeline was not kept, so the status has no pipeline to link to.
	skipped := *pipeline
	skipped.Number = 0
	workflow := &model.Workflow{Name: SkippedWorkflowName, State: model.StatusSuccess}

	if err := _forge.Status(ctx, user, repo, &skipped, workflow); err != nil {
		log.Error().Err(err).Str("repo", repo.FullName).Str("commit", pipeline.Commit).Msg("failed to report the skipped pull request status")
	}
}
