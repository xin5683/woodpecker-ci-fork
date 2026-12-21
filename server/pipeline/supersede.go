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

package pipeline

import (
	"context"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

// isPullRequestEvent reports whether event belongs to a pull request.
func isPullRequestEvent(event model.WebhookEvent) bool {
	switch event {
	case model.EventPull, model.EventPullEdited, model.EventPullClosed, model.EventPullMerged:
		return true
	}
	return false
}

// supersedesApproval reports whether the newer pipeline makes the blocked
// pipeline obsolete. Both must belong to the same pull request.
//
//   - A closed or merged pull request leaves nothing to approve.
//   - A new commit (pull_request) replaces every older run of the pull request.
//   - Any other event replaces only older runs of the same event, so editing
//     the title does not drop the approval request for the code.
func supersedesApproval(newer, blocked *model.Pipeline) bool {
	if blocked.ID == newer.ID || blocked.Status != model.StatusBlocked {
		return false
	}
	if !isPullRequestEvent(newer.Event) || !isPullRequestEvent(blocked.Event) {
		return false
	}
	if newer.Ref == "" || blocked.Ref != newer.Ref {
		return false
	}
	// Only older runs are superseded. A closed or merged pull request
	// has no number yet when this runs, as it may not create a pipeline.
	if newer.Number != 0 && blocked.Number >= newer.Number {
		return false
	}
	switch newer.Event {
	case model.EventPullClosed, model.EventPullMerged, model.EventPull:
		return true
	default:
		return blocked.Event == newer.Event
	}
}

// cancelSupersededApprovals cancels the pipelines of a pull request that
// still wait for approval and that the newer pipeline makes obsolete.
// A blocked pipeline has not run anything, so this does not depend on the
// repository's cancel-previous-pipelines setting.
func cancelSupersededApprovals(
	ctx context.Context,
	_forge forge.Forge,
	_store store.Store,
	newer *model.Pipeline,
	repo *model.Repo,
	user *model.User,
) {
	if !isPullRequestEvent(newer.Event) {
		return
	}

	active, err := _store.GetActivePipelineList(repo)
	if err != nil {
		log.Error().Err(err).Str("repo", repo.FullName).Msg("cannot list active pipelines to cancel superseded approvals")
		return
	}

	for _, blocked := range active {
		if !supersedesApproval(newer, blocked) {
			continue
		}
		log.Debug().
			Str("repo", repo.FullName).
			Int64("pipeline", blocked.Number).
			Int64("superseded-by", newer.Number).
			Str("event", string(newer.Event)).
			Msg("canceling superseded approval request")
		if err := Cancel(ctx, _forge, _store, repo, user, blocked); err != nil {
			log.Error().Err(err).Str("repo", repo.FullName).Int64("pipeline", blocked.Number).Msg("cannot cancel superseded approval request")
		}
	}
}
