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

package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/forge/common"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func Repo(c *gin.Context) *model.Repo {
	v, ok := c.Get("repo")
	if !ok {
		return nil
	}
	r, ok := v.(*model.Repo)
	if !ok {
		return nil
	}
	r.Perm = Perm(c)
	return r
}

func SetRepo() gin.HandlerFunc {
	return func(c *gin.Context) {
		var (
			_store   = store.FromContext(c)
			fullName = strings.TrimLeft(c.Param("repo_full_name"), "/")
			_repoID  = c.Param("repo_id")
			user     = User(c)
		)

		var repo *model.Repo
		var err error
		if _repoID != "" {
			var repoID int64
			repoID, err = strconv.ParseInt(_repoID, 10, 64)
			if err != nil {
				c.AbortWithStatus(http.StatusBadRequest)
				return
			}
			repo, err = _store.GetRepo(repoID)
		} else {
			repo, err = _store.GetRepoName(fullName)
		}

		if repo != nil && err == nil {
			if !AccessTokenAllowsRepo(c, repo) {
				c.String(http.StatusForbidden, "Access token is restricted to another repository")
				c.Abort()
				return
			}
			c.Set("repo", repo)
			c.Next()
			return
		}

		// debugging
		log.Debug().Err(err).Msgf("cannot find repository %s", fullName)

		if user == nil {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		if errors.Is(err, types.RecordNotExist) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		_ = c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func Perm(c *gin.Context) *model.Perm {
	v, ok := c.Get("perm")
	if !ok {
		return nil
	}
	u, ok := v.(*model.Perm)
	if !ok {
		return nil
	}
	return u
}

func SetPerm() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := User(c)
		repo := Repo(c)
		_forge, err := server.Config.Services.Manager.ForgeFromRepo(repo)
		if err != nil {
			log.Error().Err(err).Msg("Cannot get forge from repo")
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}

		perm, err := repoPermissions(c, user, repo, _forge)
		// Repository routes can keep using the cache if the forge request fails.
		if err != nil && !errors.Is(err, ErrRepoPermissionRefresh) {
			_ = c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		if user != nil {
			log.Debug().Msgf("%s granted %+v permission to %s",
				user.Login, perm, repo.FullName)
		} else {
			log.Debug().Msgf("guest granted %+v to %s", perm, repo.FullName)
		}

		c.Set("perm", perm)
		c.Next()
	}
}

// ErrRepoPermissionRefresh means the forge did not return repository permissions.
var ErrRepoPermissionRefresh = errors.New("cannot refresh repository permissions at the forge")

// CanPullRepo checks whether the user has effective read access. A grant from
// the instance role or repository visibility needs no forge permission lookup.
func CanPullRepo(ctx context.Context, user *model.User, repo *model.Repo) (bool, error) {
	if implicitRepoPermissions(user, repo).Pull {
		return true, nil
	}
	if user == nil {
		return false, nil
	}
	perm, err := cachedRepoPermissions(ctx, user, repo, nil)
	if err != nil {
		return false, err
	}
	return perm.Pull, nil
}

func implicitRepoPermissions(user *model.User, repo *model.Repo) model.Perm {
	if user != nil && user.Admin {
		return model.Perm{Pull: true, Push: true, Admin: true}
	}
	return model.Perm{
		Pull: repo.Visibility == model.VisibilityPublic || (repo.Visibility == model.VisibilityInternal && user != nil),
	}
}

func repoPermissions(ctx context.Context, user *model.User, repo *model.Repo, driver forge.Forge) (*model.Perm, error) {
	implicit := implicitRepoPermissions(user, repo)
	if user == nil {
		return &implicit, nil
	}

	perm, err := cachedRepoPermissions(ctx, user, repo, driver)
	if perm == nil {
		return nil, err
	}
	perm.Pull = perm.Pull || implicit.Pull
	perm.Push = perm.Push || implicit.Push
	perm.Admin = perm.Admin || implicit.Admin
	return perm, err
}

func cachedRepoPermissions(ctx context.Context, user *model.User, repo *model.Repo, driver forge.Forge) (*model.Perm, error) {
	_store := store.FromContext(ctx)
	perm, err := _store.PermFind(user, repo)
	if err != nil && !errors.Is(err, types.RecordNotExist) {
		log.Error().Err(err).Msgf("error fetching permission for %s %s", user.Login, repo.FullName)
	}
	if perm == nil {
		perm = new(model.Perm)
	}
	if !time.Unix(perm.Synced, 0).Add(time.Hour).Before(time.Now()) {
		return perm, nil
	}

	forgeUser := common.UserForForge(ctx, user, repo.ForgeID)
	if forgeUser.AccessToken == "" {
		return perm, nil
	}

	if driver == nil {
		driver, err = server.Config.Services.Manager.ForgeFromRepo(repo)
		if err != nil {
			return nil, fmt.Errorf("get forge for repository %s: %w", repo.FullName, err)
		}
	}
	remoteRepo, err := driver.Repo(ctx, forgeUser, repo.ForgeRemoteID, repo.Owner, repo.Name)
	if err != nil {
		return perm, fmt.Errorf("%w: %w", ErrRepoPermissionRefresh, err)
	}
	if remoteRepo == nil || remoteRepo.Perm == nil {
		return perm, ErrRepoPermissionRefresh
	}

	log.Debug().Msgf("synced user permission for %s %s", user.Login, repo.FullName)
	perm = remoteRepo.Perm
	perm.Repo = repo
	perm.RepoID = repo.ID
	perm.UserID = user.ID
	perm.Synced = time.Now().Unix()
	perm.Member = visitGrantsMembership(user, repo, perm)
	if err := _store.PermUpsert(perm); err != nil {
		return nil, fmt.Errorf("save permission for %s %s: %w", user.Login, repo.FullName, err)
	}
	return perm, nil
}

// visitGrantsMembership tells whether the forge's permission, fetched when the
// user accesses the repo, shows the user is a member of it (see model.Perm.Member)
// so it is added to their repo list before the next login sync. Read access to
// a public or internal repo is open to anyone, and forges give their admins
// full access to every repo, so neither counts. Instance admins are usually
// forge admins too, so for them only the login sync and enabling a repo count.
func visitGrantsMembership(user *model.User, repo *model.Repo, perm *model.Perm) bool {
	if user.Admin {
		return false
	}
	return perm.Push || perm.Admin || (perm.Pull && repo.Visibility == model.VisibilityPrivate)
}

func MustPull(c *gin.Context) {
	user := User(c)
	perm := Perm(c)

	if perm.Pull {
		c.Next()
		return
	}

	// debugging
	if user != nil {
		c.AbortWithStatus(http.StatusNotFound)
		log.Debug().Msgf("user %s denied read access to %s",
			user.Login, c.Request.URL.Path)
	} else {
		c.AbortWithStatus(http.StatusUnauthorized)
		log.Debug().Msgf("guest denied read access to %s %s",
			c.Request.Method,
			c.Request.URL.Path,
		)
	}
}

func MustPush(c *gin.Context) {
	user := User(c)
	perm := Perm(c)

	// if the user has push access, immediately proceed
	// the middleware execution chain.
	if perm.Push {
		c.Next()
		return
	}

	// debugging
	if user != nil {
		c.AbortWithStatus(http.StatusNotFound)
		log.Debug().Msgf("user %s denied write access to %s",
			user.Login, c.Request.URL.Path)
	} else {
		c.AbortWithStatus(http.StatusUnauthorized)
		log.Debug().Msgf("guest denied write access to %s %s",
			c.Request.Method,
			c.Request.URL.Path,
		)
	}
}
