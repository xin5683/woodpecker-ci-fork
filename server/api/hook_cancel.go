// Copyright 2026 Crow CI Authors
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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/pipeline"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// A forge asks Crow to cancel the pipelines behind some of its commit
// statuses, as Arbinel does from a pull request page. The request is signed
// with the forge's cancel secret: X-Arbinel-Signature carries "sha256=" and
// the hex HMAC-SHA256 of "<X-Arbinel-Timestamp>.<body>".
const (
	cancelHookTimestampHeader = "X-Arbinel-Timestamp"
	cancelHookSignatureHeader = "X-Arbinel-Signature"
	// A request may be this old, or this far ahead, so that a captured
	// request cannot be replayed later.
	cancelHookMaxSkew  = 5 * time.Minute
	cancelHookMaxBody  = 1 << 20
	cancelHookMaxCheck = 100
)

// cancelHookPayload is the body of a cancel request.
type cancelHookPayload struct {
	Action     string `json:"action"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	SHA   string `json:"sha"`
	Actor struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	} `json:"actor"`
	Checks []struct {
		Context   string `json:"context"`
		TargetURL string `json:"target_url"`
	} `json:"checks"`
}

// cancelTarget is the pipeline, or one workflow of it, behind a commit
// status.
type cancelTarget struct {
	RepoID int64
	Number int64
	// WorkflowPID is the workflow's PID, or 0 for the whole pipeline.
	WorkflowPID int64
}

// parseCancelTarget reads the target URL of a commit status Crow reported,
// "<host>/repos/<repo>/pipeline/<number>[/<workflow pid>]".
func parseCancelTarget(host, targetURL string) (cancelTarget, bool) {
	rest, found := strings.CutPrefix(targetURL, strings.TrimSuffix(host, "/")+"/repos/")
	if !found {
		return cancelTarget{}, false
	}
	parts := strings.Split(rest, "/")
	const pipelineParts, workflowParts = 3, 4
	if len(parts) < pipelineParts || len(parts) > workflowParts || parts[1] != "pipeline" {
		return cancelTarget{}, false
	}
	var target cancelTarget
	var err error
	if target.RepoID, err = strconv.ParseInt(parts[0], 10, 64); err != nil || target.RepoID <= 0 {
		return cancelTarget{}, false
	}
	if target.Number, err = strconv.ParseInt(parts[2], 10, 64); err != nil || target.Number <= 0 {
		return cancelTarget{}, false
	}
	if len(parts) == workflowParts {
		if target.WorkflowPID, err = strconv.ParseInt(parts[3], 10, 64); err != nil || target.WorkflowPID <= 0 {
			return cancelTarget{}, false
		}
	}
	return target, true
}

// signCancelHook returns the hex HMAC-SHA256 of "<timestamp>.<body>".
func signCancelHook(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// verifyCancelHook checks the signature and the age of a request.
func verifyCancelHook(secret, timestamp, signature string, body []byte, now time.Time) bool {
	sent, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	if skew := now.Sub(time.Unix(sent, 0)); skew > cancelHookMaxSkew || skew < -cancelHookMaxSkew {
		return false
	}
	got, found := strings.CutPrefix(signature, "sha256=")
	if !found {
		return false
	}
	return hmac.Equal([]byte(got), []byte(signCancelHook(secret, timestamp, body)))
}

// PostCancelHook cancels the pipelines behind commit statuses that a forge
// lists, as the user who asked on the forge, or as the repository's owner
// when that user never signed in to Crow. The forge has already checked that
// the user may cancel them.
//
// All checks must belong to one repository whose forge has a cancel secret,
// and that repository must be the one the request names.
func PostCancelHook(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, cancelHookMaxBody+1))
	if err != nil || len(body) > cancelHookMaxBody {
		c.String(http.StatusBadRequest, "unreadable or oversized body")
		return
	}
	var payload cancelHookPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Action != "cancel" {
		c.String(http.StatusBadRequest, "not a cancel request")
		return
	}
	if len(payload.Checks) == 0 || len(payload.Checks) > cancelHookMaxCheck {
		c.String(http.StatusBadRequest, "a cancel request lists 1 to 100 checks")
		return
	}

	targets := make([]cancelTarget, 0, len(payload.Checks))
	for _, check := range payload.Checks {
		target, ok := parseCancelTarget(server.Config.Server.Host, check.TargetURL)
		if !ok {
			c.String(http.StatusBadRequest, "not a Crow pipeline: "+check.TargetURL)
			return
		}
		if len(targets) > 0 && target.RepoID != targets[0].RepoID {
			c.String(http.StatusBadRequest, "the checks belong to more than one repository")
			return
		}
		targets = append(targets, target)
	}

	_store := store.FromContext(c)
	repo, err := _store.GetRepo(targets[0].RepoID)
	if err != nil {
		handleDBError(c, err)
		return
	}
	forgeModel, err := _store.ForgeGet(repo.ForgeID)
	if err != nil {
		handleDBError(c, err)
		return
	}
	secret := forgeModel.CancelSecret()
	if secret == "" {
		c.String(http.StatusNotFound, "cancel requests are not set up for this forge")
		return
	}
	if !verifyCancelHook(secret, c.GetHeader(cancelHookTimestampHeader), c.GetHeader(cancelHookSignatureHeader), body, time.Now()) {
		c.String(http.StatusUnauthorized, "bad or expired signature")
		return
	}
	if string(repo.ForgeRemoteID) != strconv.FormatInt(payload.Repository.ID, 10) {
		c.String(http.StatusForbidden, "the checks do not belong to the named repository")
		return
	}

	_forge, err := server.Config.Services.Manager.ForgeFromRepo(repo)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	user, err := cancelHookUser(_store, repo, model.ForgeRemoteID(strconv.FormatInt(payload.Actor.ID, 10)))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if err := forge.RefreshUserForge(c, _forge, _store, user, repo.ForgeID); err != nil {
		log.Error().Err(err).Str("repo", repo.FullName).Msg("cancel hook: cannot refresh the token to report statuses with")
		c.String(http.StatusUnauthorized, "the token of the user to cancel as has expired")
		return
	}

	canceled, skipped, err := cancelHookTargets(c, _forge, _store, repo, user, targets)
	if err != nil {
		log.Error().Err(err).Str("repo", repo.FullName).Msg("cancel hook: cannot cancel")
		_ = c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	log.Info().
		Str("repo", repo.FullName).
		Str("forge_actor", payload.Actor.Login).
		Str("crow_user", user.Login).
		Int("canceled", canceled).
		Int("skipped", skipped).
		Msg("cancel hook: canceled pipelines on behalf of the forge")
	c.JSON(http.StatusAccepted, gin.H{"canceled": canceled, "skipped": skipped})
}

// cancelHookUser returns the Crow user to cancel as, with their tokens for
// the repository's forge: the forge user who asked, or the repository's
// owner when that user has no Crow account.
func cancelHookUser(_store store.Store, repo *model.Repo, actor model.ForgeRemoteID) (*model.User, error) {
	var user *model.User
	if userForge, err := _store.UserForgeGetByRemoteID(repo.ForgeID, actor); err == nil && userForge != nil {
		if user, err = _store.GetUser(userForge.UserID); err != nil && !errors.Is(err, types.RecordNotExist) {
			return nil, err
		}
	}
	if user == nil {
		var err error
		if user, err = _store.GetUser(repo.UserID); err != nil {
			return nil, err
		}
	}
	if userForge, err := _store.UserForgeGet(user.ID, repo.ForgeID); err == nil && userForge != nil {
		user.AccessToken = userForge.AccessToken
		user.RefreshToken = userForge.RefreshToken
		user.Expiry = userForge.Expiry
		user.ForgeID = userForge.ForgeID
		user.ForgeRemoteID = userForge.ForgeRemoteID
	}
	return user, nil
}

// cancelHookTargets cancels the targets of one repository and returns how
// many pipelines or workflows it canceled, and how many had already ended
// or did not exist. A pipeline whose every active workflow is named, or
// that is named as a whole, is canceled as a whole.
func cancelHookTargets(c *gin.Context, _forge forge.Forge, _store store.Store, repo *model.Repo, user *model.User, targets []cancelTarget) (canceled, skipped int, err error) {
	byNumber := map[int64][]int64{}
	var numbers []int64
	for _, target := range targets {
		if _, seen := byNumber[target.Number]; !seen {
			numbers = append(numbers, target.Number)
		}
		byNumber[target.Number] = append(byNumber[target.Number], target.WorkflowPID)
	}

	// done counts a cancel that found nothing left to cancel.
	done := func(err error) error {
		var badRequest *pipeline.ErrBadRequest
		var notFound *pipeline.ErrNotFound
		if errors.As(err, &badRequest) || errors.As(err, &notFound) {
			skipped++
			return nil
		}
		return err
	}

	for _, number := range numbers {
		pl, err := _store.GetPipelineNumber(repo, number)
		if errors.Is(err, types.RecordNotExist) {
			skipped++
			continue
		}
		if err != nil {
			return canceled, skipped, err
		}
		workflows, err := _store.WorkflowGetTree(pl)
		if err != nil {
			return canceled, skipped, err
		}

		pids := byNumber[number]
		if coversPipeline(pids, workflows) {
			if err := pipeline.Cancel(c, _forge, _store, repo, user, pl); err != nil {
				if err := done(err); err != nil {
					return canceled, skipped, err
				}
				continue
			}
			canceled++
			continue
		}
		for _, pid := range pids {
			workflow := workflowByPID(workflows, pid)
			if workflow == nil {
				skipped++
				continue
			}
			if err := pipeline.CancelWorkflow(c, _forge, _store, repo, user, pl, workflow.ID); err != nil {
				if err := done(err); err != nil {
					return canceled, skipped, err
				}
				continue
			}
			canceled++
		}
	}
	return canceled, skipped, nil
}

// coversPipeline reports whether pids, the workflow PIDs named for one
// pipeline (0 naming the whole pipeline), cover every workflow of it that is
// still running or waiting.
func coversPipeline(pids []int64, workflows []*model.Workflow) bool {
	named := map[int64]bool{}
	for _, pid := range pids {
		if pid == 0 {
			return true
		}
		named[pid] = true
	}
	for _, workflow := range workflows {
		active := workflow.State == model.StatusRunning || workflow.State == model.StatusPending || workflow.State == model.StatusBlocked
		if active && !named[int64(workflow.PID)] {
			return false
		}
	}
	return true
}

func workflowByPID(workflows []*model.Workflow, pid int64) *model.Workflow {
	for _, workflow := range workflows {
		if int64(workflow.PID) == pid {
			return workflow
		}
	}
	return nil
}
