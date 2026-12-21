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

package api

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/singleflight"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// repoMembershipSyncInterval is how long the repo list trusts the last sync of
// the user's repos from their forges. Sessions outlive a login by days, so
// without this a user would not see repos of an org they joined, or the repos
// the membership backfill left out, until they logged in again.
const repoMembershipSyncInterval = time.Hour

// The time of each user's last sync on this server instance, by user ID. It
// is not persisted: after a restart every user is synced once more on their
// first repo list.
var (
	repoMembershipSynced sync.Map
	repoMembershipGroup  singleflight.Group
)

// repoMembershipFresh tells whether the user's repos were synced within
// repoMembershipSyncInterval.
func repoMembershipFresh(userID int64) bool {
	v, ok := repoMembershipSynced.Load(userID)
	if !ok {
		return false
	}
	last, ok := v.(time.Time)
	return ok && time.Since(last) < repoMembershipSyncInterval
}

// syncRepoMembershipIfStale syncs the user's repos from their forges unless
// that happened within repoMembershipSyncInterval. Concurrent calls for the
// same user share one sync.
func syncRepoMembershipIfStale(c *gin.Context, user *model.User, _store store.Store) {
	if repoMembershipFresh(user.ID) {
		return
	}
	_, err, _ := repoMembershipGroup.Do(strconv.FormatInt(user.ID, 10), func() (any, error) {
		if repoMembershipFresh(user.ID) {
			return nil, nil
		}
		return nil, updateRepoPermissions(c, user, _store)
	})
	if err != nil {
		log.Error().Err(err).Int64("user_id", user.ID).Msg("cannot sync the user's repo list")
	}
}

// updateRepoPermissions syncs the user's permissions and repo list membership,
// see model.Perm.Member, from the repo list of each forge the user linked.
func updateRepoPermissions(c *gin.Context, user *model.User, _store store.Store) error {
	// Count failed attempts too, so a forge that is down or a token that
	// cannot be refreshed is not queried on every repo list.
	defer repoMembershipSynced.Store(user.ID, time.Now())

	userForges, err := _store.UserForgeList(user.ID)
	if err != nil {
		return fmt.Errorf("failed to get user forges: %w", err)
	}

	for _, uf := range userForges {
		_forge, err := server.Config.Services.Manager.ForgeByID(uf.ForgeID)
		if err != nil {
			log.Error().Err(err).Int64("forge_id", uf.ForgeID).Msg("cannot get forge by ID for permission sync, skipping")
			continue
		}

		// Build a user with this forge's credentials
		forgeUser := *user
		forgeUser.ForgeID = uf.ForgeID
		forgeUser.AccessToken = uf.AccessToken
		forgeUser.RefreshToken = uf.RefreshToken
		forgeUser.Expiry = uf.Expiry

		// Outside a login the stored token may have expired.
		if err := forge.RefreshUserForge(c, _forge, _store, &forgeUser, uf.ForgeID); err != nil {
			log.Warn().Err(err).Int64("forge_id", uf.ForgeID).Msg("cannot refresh the forge token, keeping the user's repo list as it is")
			continue
		}

		// The forge lists the repos the user owns, collaborates on or reaches
		// through a team or org, so these are the repos the user is a member
		// of. Forge admin rights do not add repos to it.
		repos, reposErr := _forge.Repos(c, &forgeUser)
		memberRepoIDs := make([]int64, 0, len(repos))

		for _, forgeRepo := range repos {
			dbRepo, err := _store.GetRepoByForgeAndRemoteID(uf.ForgeID, forgeRepo.ForgeRemoteID)
			if err != nil && errors.Is(err, types.RecordNotExist) {
				continue
			}
			if err != nil {
				log.Error().Err(err).Msg("failed to get repo by forge ID during permission sync")
				continue
			}

			if !dbRepo.IsActive {
				continue
			}

			log.Debug().Msgf("synced user permission for user %s and repo %s", user.Login, dbRepo.FullName)
			perm := forgeRepo.Perm
			perm.Repo = dbRepo
			perm.RepoID = dbRepo.ID
			perm.UserID = user.ID
			perm.Synced = time.Now().Unix()
			perm.Member = true
			if err := _store.PermUpsert(perm); err != nil {
				log.Error().Err(err).Msg("failed to upsert permission during sync")
				continue
			}
			memberRepoIDs = append(memberRepoIDs, dbRepo.ID)
		}

		// A partial list would drop repos the user is still a member of.
		if reposErr != nil {
			log.Warn().Err(reposErr).Int64("forge_id", uf.ForgeID).Msg("cannot list the user's repos, keeping their repo list as it is")
			continue
		}
		if err := _store.PermResetMembership(user.ID, uf.ForgeID, memberRepoIDs); err != nil {
			log.Error().Err(err).Int64("forge_id", uf.ForgeID).Msg("failed to update the user's repo list during sync")
		}
	}

	return nil
}
