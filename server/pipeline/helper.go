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
	"errors"
	"fmt"
	"slices"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/pipeline/errors/types"
	"codefloe.com/crowci/crow/v7/server/forge"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

func updatePipelineStatus(ctx context.Context, forge forge.Forge, store store.Store, pipeline *model.Pipeline, repo *model.Repo, user *model.User) {
	for _, workflow := range pipeline.Workflows {
		if err := SetCommitStatus(ctx, forge, store, user, repo, pipeline, workflow); err != nil {
			return
		}
	}
}

// SetCommitStatus sends the state of a workflow to the forge as a commit
// status, with the token of the given user.
//
// The forge refuses it when that user cannot write to the repository, and the
// commit then shows nothing of a pipeline that looks fine in Crow. A refused
// status is therefore logged and kept as a warning of the pipeline, where the
// web UI and the API show it.
//
// Every other failure is logged only. An expired token, a state the forge does
// not accept twice or a forge that is down says nothing about the user's
// access, and the next status may arrive again.
func SetCommitStatus(ctx context.Context, _forge forge.Forge, _store store.Store, user *model.User, repo *model.Repo, pipeline *model.Pipeline, workflow *model.Workflow) error {
	err := _forge.Status(ctx, user, repo, pipeline, workflow)
	if err != nil {
		log.Error().Err(err).Str("user", user.Login).Msgf("error setting commit status for %s/%d", repo.FullName, pipeline.Number)
		if errors.Is(err, &forge_types.ErrStatusRefused{}) {
			warnCommitStatusRefused(_store, pipeline, repo, user)
		}
	}
	return err
}

// warnCommitStatusRefused adds the warning about a refused commit status to
// the pipeline, once for each user whose token was used.
//
// It saves the pipeline's errors only: the caller's copy of the pipeline can be
// older than the stored one, and writing all of it would undo what another
// workflow of the pipeline saved in the meantime.
func warnCommitStatusRefused(_store store.Store, pipeline *model.Pipeline, repo *model.Repo, user *model.User) {
	warning := commitStatusWarning(repo, user, forgeLogin(_store, user, repo))
	if slices.ContainsFunc(pipeline.Errors, func(e *types.PipelineError) bool {
		return e != nil && e.Message == warning.Message
	}) {
		return
	}

	pipeline.Errors = append(pipeline.Errors, warning)
	if err := _store.UpdatePipelineErrors(pipeline); err != nil {
		log.Error().Err(err).Msgf("error saving the commit status warning for %s/%d", repo.FullName, pipeline.Number)
	}
}

// forgeLogin returns the name of the user's account on the forge of the
// repository. It differs from the login in Crow when the user linked that
// forge to an account that came from another one.
func forgeLogin(_store store.Store, user *model.User, repo *model.Repo) string {
	if userForge, err := _store.UserForgeGet(user.ID, repo.ForgeID); err == nil && userForge != nil && userForge.ForgeLogin != "" {
		return userForge.ForgeLogin
	}
	return user.Login
}

// commitStatusWarning tells a repository admin that the forge refused a commit
// status, with whose token it was sent and what to do about it.
//
// The answer of the forge is left to the server log. It can hold whatever the
// forge or a proxy in front of it sent, and everybody who may see the pipeline
// reads this message.
func commitStatusWarning(repo *model.Repo, user *model.User, login string) *types.PipelineError {
	message := "The forge refused a commit status of this pipeline, so the commit may show no result there or an outdated one.\n\n"

	if user.ID == repo.UserID {
		message += fmt.Sprintf("Crow sends the statuses of this repository with the forge token of `%[1]s`, who activated it in Crow or took it over since, and the forge does not let `%[1]s` write to `%[2]s`."+
			" Give `%[1]s` write access to the repository again, or take it over as one of its admins with `crow repo chown %[2]s`.",
			login, repo.FullName)
	} else {
		message += fmt.Sprintf("Crow sent this status with the forge token of `%[1]s`, and the forge does not let `%[1]s` write to `%[2]s`.",
			login, repo.FullName)
	}

	return &types.PipelineError{
		Type:      types.PipelineErrorTypeGeneric,
		Message:   message,
		IsWarning: true,
	}
}
