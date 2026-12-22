// Copyright 2022 Woodpecker Authors
// Copyright 2021 Informatyka Boguslawski sp. z o.o. sp.k., http://www.ib.pl/
// Copyright 2018 Drone.IO Inc.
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

package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/authz"
	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/grpc"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pipeline"
	"codefloe.com/crowci/crow/v7/server/queue"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/shared/token"
)

// GetQueueInfo returns pipeline queue information with agent details.
func GetQueueInfo(c *gin.Context) {
	info := server.Config.Services.Queue.Info(c)
	_store := store.FromContext(c)
	now := time.Now()

	agents, err := _store.AgentList(&model.AgentListOptions{ListOptions: model.ListOptions{All: true}})
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}

	running := make(map[int64]int, len(agents))
	for _, task := range info.Running {
		running[task.AgentID]++
	}

	var autoscalers []*model.Autoscaler
	if len(info.Pending) > 0 {
		enabled := true
		autoscalers, err = _store.AutoscalerList(&model.AutoscalerListOptions{ListOptions: model.ListOptions{All: true}, Enabled: &enabled})
		if err != nil {
			// The queue itself is what an operator came for, so show it without the autoscaler hint.
			log.Warn().Err(err).Msg("queue info: could not list autoscalers")
		}
	}

	enrich := queueTaskEnricher{
		store:      _store,
		agentNames: make(map[int64]string, len(agents)),
		pipelines:  loadQueuePipelines(_store, info.Pending, info.WaitingOnDeps, info.Running),
		stuck: stuckClassifier{
			queued:    pipeline.QueuedTaskIDs(info),
			threshold: server.Config.Pipeline.QueueStuckThreshold,
			now:       now,
		},
	}
	summaries := make([]model.QueueAgent, 0, len(agents))
	for _, agent := range agents {
		enrich.agentNames[agent.ID] = agent.Name
		summaries = append(summaries, model.QueueAgent{
			ID:                     agent.ID,
			Name:                   agent.Name,
			Running:                running[agent.ID],
			Capacity:               agent.Capacity,
			LastContact:            agent.LastContact,
			WorkflowPollingHealthy: agent.WorkflowPollingHealthy,
			NoSchedule:             agent.NoSchedule,
		})
	}

	// The database queue keeps canceled rows for a while so that other server
	// instances notice the cancel. For an operator those tasks are gone; only
	// the running counts above keep them, as the scheduler's capacity check does.
	queued := withoutCanceled(info.Pending)
	placement := grpc.NewPlacementChecker(agents, autoscalers, running, now)
	pending := enrich.tasks(queued, false)
	for i, task := range queued {
		if task.AgentID == 0 {
			pending[i].Placement = placement.Check(task)
		}
	}
	waiting := enrich.tasks(withoutCanceled(info.WaitingOnDeps), true)
	active := enrich.tasks(withoutCanceled(info.Running), false)

	c.JSON(http.StatusOK, model.QueueInfo{
		Pending:       pending,
		WaitingOnDeps: waiting,
		Running:       active,
		Agents:        summaries,
		Stats: struct {
			WorkerCount        int `json:"worker_count"`
			PendingCount       int `json:"pending_count"`
			WaitingOnDepsCount int `json:"waiting_on_deps_count"`
			RunningCount       int `json:"running_count"`
		}{
			WorkerCount:        info.Stats.Workers,
			PendingCount:       len(pending),
			WaitingOnDepsCount: len(waiting),
			RunningCount:       len(active),
		},
		Paused:         info.Paused,
		StuckThreshold: int64(enrich.stuck.threshold.Seconds()),
	})
}

// queueHistoryPoints is enough for a chart and keeps the answer small.
const queueHistoryPoints = 96

// GetQueueHistory returns the size of the queue over the last hours, from the
// samples the stuck queue sweeper records.
func GetQueueHistory(c *gin.Context) {
	hours, err := strconv.Atoi(c.DefaultQuery("hours", "24"))
	if err != nil || !slices.Contains([]int{6, 24, 72}, hours) {
		c.String(http.StatusBadRequest, "hours must be 6, 24 or 72")
		return
	}

	now := time.Now()
	from := now.Add(-time.Duration(hours) * time.Hour)
	samples, err := store.FromContext(c).QueueSampleList(from.Unix())
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, pipeline.QueueBacklog(samples, from, now, queueHistoryPoints))
}

func withoutCanceled(tasks []*model.Task) []*model.Task {
	return slices.DeleteFunc(slices.Clone(tasks), func(task *model.Task) bool { return task.Canceled != 0 })
}

// stuckClassifier holds what queueTaskEnricher needs to flag stuck tasks.
type stuckClassifier struct {
	queued    map[string]bool
	threshold time.Duration
	now       time.Time
}

// loadQueuePipelines loads the pipelines of the given tasks in one query, as
// the queue page asks for them every few seconds and a queue can be long.
// A failed lookup leaves the map empty: the tasks stay listed without their
// pipeline details, because the page is where a leftover task gets canceled.
func loadQueuePipelines(s store.Store, lists ...[]*model.Task) map[int64]*model.Pipeline {
	seen := make(map[int64]bool)
	ids := make([]int64, 0)
	for _, list := range lists {
		for _, task := range list {
			if task.PipelineID != 0 && !seen[task.PipelineID] {
				seen[task.PipelineID] = true
				ids = append(ids, task.PipelineID)
			}
		}
	}

	pipelines, err := s.GetPipelinesByIDs(ids)
	if err != nil {
		log.Error().Err(err).Msg("queue info: could not load pipelines")
	}
	byID := make(map[int64]*model.Pipeline, len(pipelines))
	for _, p := range pipelines {
		byID[p.ID] = p
	}
	return byID
}

// queueTaskEnricher adds what the API shows about a task beyond the task itself.
type queueTaskEnricher struct {
	store      store.Store
	agentNames map[int64]string
	pipelines  map[int64]*model.Pipeline
	stuck      stuckClassifier
}

// agentName finds an agent's name, keeping every answer so that a deleted
// agent is looked up once rather than once per task.
func (e queueTaskEnricher) agentName(agentID int64) string {
	name, cached := e.agentNames[agentID]
	if !cached {
		if agent, err := e.store.AgentFind(agentID); err == nil && agent != nil {
			name = agent.Name
		}
		e.agentNames[agentID] = name
	}
	if name == "" {
		// Agent not found (possibly deleted), use a placeholder.
		return fmt.Sprintf("agent-%d (deleted)", agentID)
	}
	return name
}

// tasks converts tasks to their API form.
func (e queueTaskEnricher) tasks(tasks []*model.Task, waiting bool) []model.QueueTask {
	result := make([]model.QueueTask, 0, len(tasks))

	for _, task := range tasks {
		taskResponse := model.QueueTask{
			Task:             *task,
			AwaitingApproval: task.RequiresApproval && task.ApprovalState == model.ApprovalPending,
		}

		if task.AgentID != 0 {
			taskResponse.AgentName = e.agentName(task.AgentID)
		}

		if p, ok := e.pipelines[task.PipelineID]; ok {
			taskResponse.PipelineNumber = p.Number
			taskResponse.PipelineCreated = p.Created
			taskResponse.PipelineStarted = p.Started
		}
		taskResponse.StuckReason = pipeline.StuckReason(task, waiting, e.stuck.queued, taskResponse.PipelineCreated, e.stuck.threshold, e.stuck.now)

		result = append(result, taskResponse)
	}
	return result
}

// PauseQueue pauses the pipeline queue.
func PauseQueue(c *gin.Context) {
	server.Config.Services.Queue.Pause()
	c.Status(http.StatusNoContent)
}

// ResumeQueue resumes the pipeline queue.
func ResumeQueue(c *gin.Context) {
	server.Config.Services.Queue.Resume()
	c.Status(http.StatusNoContent)
}

// CancelQueueTask cancels an individual running task.
func CancelQueueTask(c *gin.Context) {
	taskID := c.Param("task_id")
	info := server.Config.Services.Queue.Info(c)
	for _, task := range info.Running {
		if task.ID != taskID {
			continue
		}

		if err := server.Config.Services.Queue.Error(c, taskID, queue.ErrCancel); err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}

		c.Status(http.StatusNoContent)
		return
	}

	c.String(http.StatusNotFound, "running task not found")
}

// maxBatchCancelTasks bounds one batch cancel request.
const maxBatchCancelTasks = 500

// CancelQueueTasks cancels a batch of queued or running tasks together with
// their workflows.
func CancelQueueTasks(c *gin.Context) {
	var req model.QueueCancelTasksRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.String(http.StatusBadRequest, "invalid request body: %s", err)
		return
	}
	if len(req.TaskIDs) == 0 {
		c.String(http.StatusBadRequest, "task_ids must not be empty")
		return
	}
	if len(req.TaskIDs) > maxBatchCancelTasks {
		c.String(http.StatusBadRequest, "at most %d tasks can be canceled at once", maxBatchCancelTasks)
		return
	}

	failed := pipeline.CancelQueuedTasks(c, store.FromContext(c), req.TaskIDs)
	c.JSON(http.StatusOK, model.QueueCancelTasksResponse{
		Canceled: len(req.TaskIDs) - len(failed),
		Failed:   failed,
	})
}

// BlockTilQueueHasRunningItem blocks until the pipeline queue has no running items.
func BlockTilQueueHasRunningItem(c *gin.Context) {
	const pollInterval = 500 * time.Millisecond
	for {
		info := server.Config.Services.Queue.Info(c)
		if info.Stats.Running == 0 {
			break
		}
		// Avoid a hot spin while waiting for the queue to drain; also bail out
		// early if the client disconnects or the request is canceled.
		select {
		case <-c.Request.Context().Done():
			return
		case <-time.After(pollInterval):
		}
	}
	c.Status(http.StatusNoContent)
}

// PostHook handles incoming webhook from forge.
func PostHook(c *gin.Context) {
	log.Trace().Msg("PostHook: entered handler")
	_store := store.FromContext(c)

	//
	// 1. Check if the webhook is valid and authorized
	//

	var repo *model.Repo

	_, err := token.ParseRequest([]token.Type{token.HookToken}, c.Request, func(t *token.Token) (string, error) {
		var err error
		repo, err = getRepoFromToken(_store, t)
		if err != nil {
			return "", err
		}

		return repo.Hash, nil
	})
	if err != nil {
		msg := "failure to parse token from hook"
		log.Error().Err(err).Msg(msg)
		c.String(http.StatusBadRequest, msg)
		return
	}

	if repo == nil {
		msg := "failure to get repo from token"
		log.Error().Msg(msg)
		c.String(http.StatusBadRequest, msg)
		return
	}

	log.Trace().Str("repo", repo.FullName).Int64("repo-id", repo.ID).Msg("PostHook: token parsed, got repo")

	_forge, err := server.Config.Services.Manager.ForgeFromRepo(repo)
	if err != nil {
		log.Error().Err(err).Int64("repo-id", repo.ID).Msgf("Cannot get forge with id: %d", repo.ForgeID)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	//
	// 2. Check the signature of the payload, on the forges that sign it
	//

	if verifier, ok := _forge.(forge.HookVerifier); ok {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, hookBody(c.Request), maxHookBody))
		if err != nil {
			log.Warn().Err(err).Str("repo", repo.FullName).Msg("cannot read hook body")
			c.String(http.StatusBadRequest, "failure to read hook body")
			return
		}
		if err := verifier.VerifyHook(c.Request, body, repo); err != nil {
			log.Warn().Err(err).Str("repo", repo.FullName).Int64("repo-id", repo.ID).
				Msg("rejecting hook: repair the repository if its webhook has no secret")
			c.String(http.StatusUnauthorized, "failure to verify hook signature")
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
	}

	//
	// 3. Parse the webhook data
	//

	repoFromForge, pipelineFromForge, err := _forge.Hook(c, c.Request)
	log.Trace().
		Bool("has-repo", repoFromForge != nil).
		Bool("has-pipeline", pipelineFromForge != nil).
		Err(err).
		Msg("PostHook: forge.Hook returned")
	if err != nil {
		if errors.Is(err, &types.ErrIgnoreEvent{}) {
			msg := fmt.Sprintf("forge driver: %s", err)
			log.Debug().Err(err).Msg(msg)
			c.String(http.StatusOK, msg)
			return
		}

		msg := fmt.Sprintf("failure to parse hook: %v", err)
		log.Error().Err(err).Msg("failure to parse hook")
		c.String(http.StatusBadRequest, msg)
		return
	}

	if pipelineFromForge == nil {
		msg := "ignoring hook: hook parsing resulted in empty pipeline"
		log.Debug().Msg(msg)
		c.String(http.StatusOK, msg)
		return
	}
	if repoFromForge == nil {
		msg := "failure to ascertain repo from hook"
		log.Debug().Msg(msg)
		c.String(http.StatusBadRequest, msg)
		return
	}

	//
	// 4. Check the repo from the token is matching the repo returned by the forge
	//

	if repo.ForgeRemoteID != repoFromForge.ForgeRemoteID {
		log.Warn().Msgf("ignoring hook: repo %s does not match the repo from the token", repo.FullName)
		c.String(http.StatusBadRequest, "failure to parse token from hook")
		return
	}

	//
	// 5. Check if the repo is active and has an owner
	//

	if !repo.IsActive {
		log.Debug().Msgf("ignoring hook: repo %s is inactive", repoFromForge.FullName)
		c.Status(http.StatusNoContent)
		return
	}

	if repo.UserID == 0 {
		log.Warn().Msgf("ignoring hook. repo %s has no owner.", repo.FullName)
		c.Status(http.StatusNoContent)
		return
	}

	user, err := _store.GetUser(repo.UserID)
	if err != nil {
		handleDBError(c, err)
		return
	}

	// For multi-forge support: use tokens from UserForge if available for this repo's forge.
	// This ensures we use the correct OAuth tokens for the forge the repo belongs to.
	if userForge, ufErr := _store.UserForgeGet(user.ID, repo.ForgeID); ufErr == nil && userForge != nil {
		user.AccessToken = userForge.AccessToken
		user.RefreshToken = userForge.RefreshToken
		user.Expiry = userForge.Expiry
		user.ForgeID = userForge.ForgeID
		user.ForgeRemoteID = userForge.ForgeRemoteID
		log.Debug().
			Int64("user_id", user.ID).
			Int64("forge_id", repo.ForgeID).
			Str("forge_login", userForge.ForgeLogin).
			Msg("using UserForge tokens for webhook")
	}

	// Always use RefreshUserForge since the user_forges table is the canonical
	// source of truth for tokens (the users table is no longer updated on login).
	if refreshErr := forge.RefreshUserForge(c, _forge, _store, user, repo.ForgeID); refreshErr != nil {
		log.Error().Err(refreshErr).Msg("Failed to refresh user auth token")
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.String(http.StatusUnauthorized, "Your authorization has expired and couldn't be refreshed automatically. Please log in again")
		c.Abort()
		return
	}

	//
	// 6. Update the repo
	//

	// The payload alone never changes who owns the repo, what it is called,
	// where it is cloned from or whether it is private: the forge confirms it.
	if from := confirmedHookRepo(c, _forge, user, repo, repoFromForge); from != nil {
		if repo.FullName != from.FullName {
			// create a redirection
			err = _store.CreateRedirection(&model.Redirection{ForgeID: repo.ForgeID, RepoID: repo.ID, FullName: repo.FullName})
			if err != nil {
				_ = c.AbortWithError(http.StatusInternalServerError, err)
				return
			}
		}
		repo.Update(from)
	}
	// A repo transferred to another owner must leave its previous org, or its
	// pipelines keep receiving that org's secrets and registries.
	if err := syncRepoOrg(c, _store, _forge, user, repo); err != nil {
		log.Error().Err(err).Str("repo", repo.FullName).Msg("failed to update repo organization")
		c.String(http.StatusInternalServerError, "failed to update repo organization")
		return
	}
	err = _store.UpdateRepo(repo)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}

	//
	// 7. Check if pull requests are allowed for this repo
	//

	if (pipelineFromForge.Event == model.EventPull || pipelineFromForge.Event == model.EventPullClosed || pipelineFromForge.Event == model.EventPullEdited) && !repo.AllowPull {
		log.Debug().Str("repo", repo.FullName).Msg("ignoring hook: pull requests are disabled for this repo in crow")
		c.Status(http.StatusNoContent)
		return
	}

	//
	// 8. Check the repo's deploy rules for forge deployment events
	//

	if pipelineFromForge.Event == model.EventDeploy {
		if !repo.AllowDeploy {
			log.Debug().Str("repo", repo.FullName).Msg("ignoring hook: deployments are disabled for this repo in crow")
			c.Status(http.StatusNoContent)
			return
		}
		allowed, reason, err := authz.CanDeployAsForgeSender(c, _store, server.Config.Services.Manager, pipelineFromForge.SenderForgeRemoteID, repo)
		if err != nil {
			log.Error().Err(err).Str("repo", repo.FullName).Str("reason", reason).Msg("cannot check deploy permission for hook")
			c.String(http.StatusInternalServerError, "cannot check deploy permission")
			return
		}
		if !allowed {
			log.Debug().Str("repo", repo.FullName).Str("sender", pipelineFromForge.Sender).Str("reason", reason).Msg("rejecting deployment hook")
			c.String(http.StatusForbidden, reason)
			return
		}
	}

	//
	// 9. Finally create a pipeline
	//

	log.Trace().Str("repo", repo.FullName).Str("event", string(pipelineFromForge.Event)).Msg("PostHook: about to create pipeline")
	pl, err := pipeline.Create(c, _store, repo, pipelineFromForge)
	if err != nil {
		log.Trace().Err(err).Str("repo", repo.FullName).Msg("PostHook: pipeline creation failed")
		handlePipelineErr(c, err)
	} else {
		log.Trace().Str("repo", repo.FullName).Int64("pipeline-id", pl.ID).Msg("PostHook: pipeline created successfully")
		c.JSON(http.StatusOK, pl)
	}
}

// maxHookBody bounds the webhook body that is read to check its signature.
const maxHookBody = 32 << 20

// hookBody returns the body of a webhook request, which is nil for a request
// built without one.
func hookBody(r *http.Request) io.ReadCloser {
	if r.Body == nil {
		return http.NoBody
	}
	return r.Body
}

// confirmedHookRepo returns the repository data a webhook may store for repo,
// or nil when the stored data must stay as it is.
//
// A payload that agrees with the stored repository about its owner, name,
// clone URLs and privacy is used as sent. One that differs is only a hint
// that the repository changed on the forge: the repository is read from the
// forge again by its remote ID with the credentials of its owner, and that
// answer is stored instead. When the forge cannot be asked, nothing changes
// and the event is handled for the repository as stored.
func confirmedHookRepo(ctx context.Context, _forge forge.Forge, user *model.User, repo, fromHook *model.Repo) *model.Repo {
	if !hookChangesRepo(repo, fromHook) {
		return fromHook
	}

	fromForge, err := _forge.Repo(ctx, user, repo.ForgeRemoteID, repo.Owner, repo.Name)
	if err != nil {
		log.Warn().Err(err).Str("repo", repo.FullName).Int64("repo-id", repo.ID).
			Msg("cannot confirm the repo change of a hook with the forge, keeping the stored repo")
		return nil
	}
	if fromForge == nil || fromForge.ForgeRemoteID != repo.ForgeRemoteID {
		log.Warn().Str("repo", repo.FullName).Int64("repo-id", repo.ID).
			Msg("forge returned another repo while confirming a hook, keeping the stored repo")
		return nil
	}
	return fromForge
}

// hookChangesRepo reports whether a webhook payload names another owner,
// name, clone URL or privacy than the stored repository.
func hookChangesRepo(repo, fromHook *model.Repo) bool {
	return repo.Owner != fromHook.Owner ||
		repo.Name != fromHook.Name ||
		repo.FullName != fromHook.FullName ||
		repo.IsSCMPrivate != fromHook.IsSCMPrivate ||
		(fromHook.Clone != "" && repo.Clone != fromHook.Clone) ||
		(fromHook.CloneSSH != "" && repo.CloneSSH != fromHook.CloneSSH)
}

func getRepoFromToken(store store.Store, t *token.Token) (*model.Repo, error) {
	if t.Get("repo-forge-remote-id") != "" {
		remoteID := model.ForgeRemoteID(t.Get("repo-forge-remote-id"))

		// Use both forge ID and remote ID for proper multi-forge support
		if forgeIDStr := t.Get("forge-id"); forgeIDStr != "" {
			forgeID, err := strconv.ParseInt(forgeIDStr, 10, 64)
			if err != nil {
				return nil, err
			}
			return store.GetRepoByForgeAndRemoteID(forgeID, remoteID)
		}

		// Fallback for legacy tokens without forge-id
		return store.GetRepoForgeID(remoteID)
	}

	// get the repo by the repo-id
	// TODO: remove in next major
	repoID, err := strconv.ParseInt(t.Get("repo-id"), 10, 64)
	if err != nil {
		return nil, err
	}
	return store.GetRepo(repoID)
}
