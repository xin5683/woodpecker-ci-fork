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

package pipeline

import (
	"context"
	"fmt"
	"strings"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	"codefloe.com/crowci/crow/v7/server/store"
)

// Cancel the pipeline and returns the status.
func Cancel(ctx context.Context, _forge forge.Forge, store store.Store, repo *model.Repo, user *model.User, pipeline *model.Pipeline) error {
	if pipeline.Status != model.StatusRunning && pipeline.Status != model.StatusPending && pipeline.Status != model.StatusBlocked {
		return &ErrBadRequest{Msg: "Cannot cancel a non-running or non-pending or non-blocked pipeline"}
	}

	workflows, err := store.WorkflowGetTree(pipeline)
	if err != nil {
		return &ErrNotFound{Msg: err.Error()}
	}

	// First cancel/evict steps in the queue in one go
	var (
		stepsToCancel []string
		stepsToEvict  []string
	)
	for _, workflow := range workflows {
		if workflow.State == model.StatusRunning {
			stepsToCancel = append(stepsToCancel, fmt.Sprint(workflow.ID))
		}
		if workflow.State == model.StatusPending {
			stepsToEvict = append(stepsToEvict, fmt.Sprint(workflow.ID))
		}
		// A workflow behind an approval gate of a started pipeline waits in
		// the queue. A pipeline that is blocked as a whole was never queued.
		// The pipeline reads as blocked in both cases once a gate is reached,
		// so the gate of the workflow itself decides: see waitsAtGate.
		if waitsAtGate(workflow) || (workflow.State == model.StatusBlocked && pipeline.Status != model.StatusBlocked) {
			stepsToEvict = append(stepsToEvict, fmt.Sprint(workflow.ID))
		}
	}

	if len(stepsToEvict) != 0 {
		if err := server.Config.Services.Queue.EvictAtOnce(ctx, stepsToEvict); err != nil {
			log.Error().Err(err).Msgf("queue: evict_at_once: %v", stepsToEvict)
		}
		if err := server.Config.Services.Queue.ErrorAtOnce(ctx, stepsToEvict, queue.ErrCancel); err != nil {
			log.Error().Err(err).Msgf("queue: evict_at_once: %v", stepsToEvict)
		}
	}
	if len(stepsToCancel) != 0 {
		if err := server.Config.Services.Queue.ErrorAtOnce(ctx, stepsToCancel, queue.ErrCancel); err != nil {
			log.Error().Err(err).Msgf("queue: evict_at_once: %v", stepsToCancel)
		}
	}

	// Update the DB status for each workflow and its steps. Pending work, and
	// work still waiting for approval, is marked skipped; running work is
	// marked killed immediately rather than waiting for the agent to ack the
	// cancel signal. Marking running workflows
	// killed here makes a canceled/superseded pipeline deterministically
	// resolve to StatusKilled: otherwise the agent's Done report (which carries
	// the cancel error) can race the step's killed-exit update and flip the
	// workflow to StatusFailure, wrongly triggering a failure notification.
	//
	// Work that waits for approval is marked skipped like pending work: the
	// pipeline is killed, so nobody can approve it any more, and nothing of it
	// may read as still waiting. That is every workflow and step of a pipeline
	// that waits as a whole, and a workflow that waits at a gate of its own.
	for _, workflow := range workflows {
		switch workflow.State {
		case model.StatusPending, model.StatusBlocked:
			if waitsAtGate(workflow) {
				// The gate is closed with the workflow, as undecided as that
				// of a workflow that is canceled before it gets to its gate:
				// an approval would otherwise start a workflow of a pipeline
				// that was canceled.
				workflow.ApprovalState = model.ApprovalNone
			}
			if _, err = UpdateWorkflowToStatusSkipped(store, *workflow); err != nil {
				log.Error().Err(err).Msgf("cannot update workflow with id %d state", workflow.ID)
			}
		case model.StatusRunning:
			if _, err = UpdateWorkflowToStatusKilled(store, *workflow); err != nil {
				log.Error().Err(err).Msgf("cannot update workflow with id %d state to killed", workflow.ID)
			}
		}
		for _, step := range workflow.Children {
			switch step.State {
			case model.StatusPending, model.StatusBlocked:
				if _, err = UpdateStepToStatusSkipped(store, *step, 0); err != nil {
					log.Error().Err(err).Msgf("cannot update step with id %d state", step.ID)
				}
			case model.StatusPreparing, model.StatusRunning:
				if _, err = UpdateStepToStatusKilled(store, *step); err != nil {
					log.Error().Err(err).Msgf("cannot update step with id %d state to killed", step.ID)
				}
				closeStepLogs(ctx, step)
			}
		}
	}

	killedPipeline, err := UpdateToStatusKilled(store, *pipeline)
	if err != nil {
		log.Error().Err(err).Msgf("UpdateToStatusKilled: %v", pipeline)
		return err
	}

	updatePipelineStatus(ctx, _forge, store, killedPipeline, repo, user)

	if killedPipeline.Workflows, err = store.WorkflowGetTree(killedPipeline); err != nil {
		return err
	}
	publishToTopic(killedPipeline, repo)

	return nil
}

// closeStepLogs ends the live log stream of a step that a cancel killed. The
// agent closes it when it reports the end of the workflow, but an agent that
// is gone never does, and the clients would follow the stream forever.
func closeStepLogs(ctx context.Context, step *model.Step) {
	if server.Config.Services.Logs == nil {
		return
	}
	if err := server.Config.Services.Logs.Close(ctx, step.ID); err != nil {
		log.Debug().Err(err).Int64("step_id", step.ID).Msg("cannot close log stream of canceled step")
	}
}

// waitsAtGate reports whether a workflow waits at an approval gate of its
// own: see BlockOnApproval. Its task is in the queue, held back until the
// gate is decided. Nothing of a pipeline that waits for approval as a whole
// was queued.
func waitsAtGate(workflow *model.Workflow) bool {
	return workflow.State == model.StatusBlocked && workflow.ApprovalState == model.ApprovalPending
}

func cancelPreviousPipelines(
	ctx context.Context,
	_forge forge.Forge,
	_store store.Store,
	pipeline *model.Pipeline,
	repo *model.Repo,
	user *model.User,
) error {
	// check this event should cancel previous pipelines
	eventIncluded := false
	for _, ev := range repo.CancelPreviousPipelineEvents {
		if ev == pipeline.Event {
			eventIncluded = true
			break
		}
	}
	if !eventIncluded {
		return nil
	}

	// get all active activeBuilds
	activeBuilds, err := _store.GetActivePipelineList(repo)
	if err != nil {
		return err
	}

	var previous []*model.Pipeline
	for _, active := range activeBuilds {
		if active.ID == pipeline.ID {
			// same pipeline. e.g. self
			continue
		}

		if sameContext(pipeline, active) {
			previous = append(previous, active)
		}
	}
	if len(previous) == 0 {
		return nil
	}

	// The pipeline that starts last does not always run the newest commit:
	// hooks are handled out of order, and a restart runs an old commit again.
	if !runsNewestCommit(ctx, _forge, pipeline, repo, user) {
		return nil
	}

	for _, active := range previous {
		if err = Cancel(ctx, _forge, _store, repo, user, active); err != nil {
			log.Error().
				Err(err).
				Str("ref", active.Ref).
				Int64("id", active.ID).
				Msg("failed to cancel pipeline")
		}
	}

	return nil
}

// sameContext reports whether the active pipeline runs for the same event and
// context as the pipeline that starts, so that the starting one may cancel it.
func sameContext(pipeline, active *model.Pipeline) bool {
	if active.Event != pipeline.Event {
		return false
	}

	switch pipeline.Event {
	case model.EventPush:
		return pipeline.Branch == active.Branch
	case model.EventTag, model.EventRelease:
		// "refs/tags/<tag>" on every forge driver.
		return pipeline.Ref == active.Ref
	case model.EventDeploy:
		return pipeline.DeployTo == active.DeployTo && pipeline.DeployTask == active.DeployTask
	case model.EventPull:
		// The ref names the pull request on every forge driver except
		// Bitbucket Data Center, which stores the source branch there. The
		// refspec "<head branch>:<base branch>" tells apart two pull requests
		// from one branch into different base branches there. Two pull
		// requests from forks with the same branch names still share both.
		return pipeline.Ref == active.Ref && pipeline.Refspec == active.Refspec
	default:
		return pipeline.Refspec == active.Refspec
	}
}

// headBranch returns the branch whose head the pipeline was created for.
// It is empty for a pipeline that does not follow a branch of the repository,
// which includes a pull request from a fork: its head branch is in the fork.
func headBranch(pipeline *model.Pipeline) string {
	switch pipeline.Event {
	case model.EventPush:
		return pipeline.Branch
	case model.EventPull:
		if pipeline.FromFork {
			return ""
		}
		// Every forge driver stores "<head branch>:<base branch>".
		head, _, _ := strings.Cut(pipeline.Refspec, ":")
		return head
	}
	return ""
}

// runsNewestCommit reports whether the pipeline runs the newest commit of its
// branch, as only that pipeline may cancel the others. The forge decides it:
// the commit has to be the current head of the branch. Neither the order in
// which pipelines are created nor the date of a commit tells it reliably.
//
// A pipeline without a branch to ask for counts as the newest one. A pipeline
// whose branch head the forge does not return does not, so it cancels nothing.
func runsNewestCommit(ctx context.Context, _forge forge.Forge, pipeline *model.Pipeline, repo *model.Repo, user *model.User) bool {
	branch := headBranch(pipeline)
	if branch == "" || pipeline.Commit == "" {
		return true
	}

	head, err := _forge.BranchHead(ctx, user, repo, branch)
	if err != nil || head == nil {
		log.Warn().
			Err(err).
			Str("repo", repo.FullName).
			Str("branch", branch).
			Int64("pipeline", pipeline.Number).
			Msg("cannot get the branch head, not canceling previous pipelines")
		return false
	}

	// Bitbucket sends an abbreviated commit hash for a pull request.
	if !strings.HasPrefix(head.SHA, pipeline.Commit) {
		log.Debug().
			Str("repo", repo.FullName).
			Str("branch", branch).
			Int64("pipeline", pipeline.Number).
			Str("commit", pipeline.Commit).
			Str("head", head.SHA).
			Msg("pipeline does not run the branch head, not canceling previous pipelines")
		return false
	}
	return true
}

// CancelWorkflow cancels a specific workflow and returns the status.
//
// Note: We intentionally do NOT gate on the parent pipeline's status here. A
// workflow can legitimately be in pending/running while the pipeline is in a
// terminal state — the typical case is an autoscaler-provisioned agent that
// dies before acking a queue.Error from a previous Cancel(), leaving the
// workflow as a "ghost" in the DB. The UI keeps showing the cancel button
// (it's gated on workflow state, not pipeline state), and the user must be
// able to clean up that ghost. The actual cancel-eligibility check happens
// against the target workflow's state below.
func CancelWorkflow(ctx context.Context, _forge forge.Forge, store store.Store, repo *model.Repo, user *model.User, pipeline *model.Pipeline, workflowID int64) error {
	workflows, err := store.WorkflowGetTree(pipeline)
	if err != nil {
		return &ErrNotFound{Msg: err.Error()}
	}

	// Find the specific workflow to cancel
	var targetWorkflow *model.Workflow
	for _, workflow := range workflows {
		if workflow.ID == workflowID {
			targetWorkflow = workflow
			break
		}
	}

	if targetWorkflow == nil {
		return &ErrNotFound{Msg: fmt.Sprintf("Workflow with ID %d not found in pipeline", workflowID)}
	}

	if targetWorkflow.State != model.StatusRunning && targetWorkflow.State != model.StatusPending {
		return &ErrBadRequest{Msg: fmt.Sprintf("Cannot cancel a workflow with status %s", targetWorkflow.State)}
	}

	// Cancel/evict the specific workflow
	switch targetWorkflow.State {
	case model.StatusRunning:
		if err := server.Config.Services.Queue.Error(ctx, fmt.Sprint(targetWorkflow.ID), queue.ErrCancel); err != nil {
			log.Error().Err(err).Msgf("queue: error: %v", targetWorkflow.ID)
		}
	case model.StatusPending:
		if err := server.Config.Services.Queue.Evict(ctx, fmt.Sprint(targetWorkflow.ID)); err != nil {
			log.Error().Err(err).Msgf("queue: evict: %v", targetWorkflow.ID)
		}
		if err := server.Config.Services.Queue.Error(ctx, fmt.Sprint(targetWorkflow.ID), queue.ErrCancel); err != nil {
			log.Error().Err(err).Msgf("queue: evict: %v", targetWorkflow.ID)
		}
	}

	// Update the DB status for the specific workflow
	switch targetWorkflow.State {
	case model.StatusPending:
		if _, err = UpdateWorkflowToStatusSkipped(store, *targetWorkflow); err != nil {
			log.Error().Err(err).Msgf("cannot update workflow with id %d state", targetWorkflow.ID)
		}
	case model.StatusRunning:
		if _, err = UpdateWorkflowToStatusKilled(store, *targetWorkflow); err != nil {
			log.Error().Err(err).Msgf("cannot update workflow with id %d state to killed", targetWorkflow.ID)
		}
	}
	for _, step := range targetWorkflow.Children {
		switch step.State {
		case model.StatusPending:
			if _, err = UpdateStepToStatusSkipped(store, *step, 0); err != nil {
				log.Error().Err(err).Msgf("cannot update step with id %d state", step.ID)
			}
		case model.StatusPreparing, model.StatusRunning:
			if _, err = UpdateStepToStatusKilled(store, *step); err != nil {
				log.Error().Err(err).Msgf("cannot update step with id %d state to killed", step.ID)
			}
			closeStepLogs(ctx, step)
		}
	}

	// Update pipeline status if needed
	if pipeline.Workflows, err = store.WorkflowGetTree(pipeline); err != nil {
		return err
	}

	// Check if all workflows are now completed/failed
	allCompleted := true
	for _, workflow := range pipeline.Workflows {
		if workflow.Running() {
			allCompleted = false
			break
		}
	}

	// If all workflows are completed, update pipeline status — but only if
	// the pipeline is still in a non-terminal state. Ghost-workflow cleanup on
	// an already-terminal pipeline must not downgrade or refresh that
	// outcome (e.g., re-pushing a stale "killed" forge status).
	pipelineActive := pipeline.Status == model.StatusRunning ||
		pipeline.Status == model.StatusPending ||
		pipeline.Status == model.StatusBlocked
	if allCompleted && pipelineActive {
		pipeline.Status = model.PipelineStatus(pipeline.Workflows)
		if err := store.UpdatePipeline(pipeline); err != nil {
			log.Error().Err(err).Msgf("UpdatePipeline: %v", pipeline)
			return err
		}
		updatePipelineStatus(ctx, _forge, store, pipeline, repo, user)
		notifyWatchersIfFinished(ctx, repo, pipeline)
	} else {
		// The other workflows keep running, so report this one's end now
		// rather than when the pipeline ends.
		for _, workflow := range pipeline.Workflows {
			if workflow.ID == targetWorkflow.ID {
				// A failure is logged and kept as a warning of the pipeline.
				_ = SetCommitStatus(ctx, _forge, store, user, repo, pipeline, workflow)
				break
			}
		}
	}

	publishToTopic(pipeline, repo)

	return nil
}
