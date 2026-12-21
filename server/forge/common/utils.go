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
	"context"
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

func ExtractHostFromCloneURL(cloneURL string) (string, error) {
	u, err := url.Parse(cloneURL)
	if err != nil {
		return "", err
	}

	if !strings.Contains(u.Host, ":") {
		return u.Host, nil
	}

	host, _, err := net.SplitHostPort(u.Host)
	if err != nil {
		return "", err
	}

	return host, nil
}

func UserToken(ctx context.Context, r *model.Repo, u *model.User) string {
	if u != nil && r != nil {
		return UserForForge(ctx, u, r.ForgeID).AccessToken
	}

	if u != nil {
		return u.AccessToken
	}

	user, err := RepoUser(ctx, r)
	if err != nil {
		log.Error().Err(err).Msg("could not get repo user")
		return ""
	}
	return user.AccessToken
}

func RepoUser(ctx context.Context, r *model.Repo) (*model.User, error) {
	_store, ok := store.TryFromContext(ctx)
	if !ok {
		return nil, errors.New("could not get store from context")
	}
	if r == nil {
		log.Error().Msg("cannot get user token by empty repo")
		return nil, errors.New("cannot get user token by empty repo")
	}
	user, err := _store.GetUser(r.UserID)
	if err != nil {
		return nil, err
	}

	return UserForForge(ctx, user, r.ForgeID), nil
}

// UserForForge returns a copy of the user with credentials scoped to the given forge.
func UserForForge(ctx context.Context, user *model.User, forgeID int64) *model.User {
	forgeUser := *user
	if _store, ok := store.TryFromContext(ctx); ok {
		if userForge, err := _store.UserForgeGet(user.ID, forgeID); err == nil && userForge != nil {
			forgeUser.AccessToken = userForge.AccessToken
			forgeUser.RefreshToken = userForge.RefreshToken
			forgeUser.Expiry = userForge.Expiry
			forgeUser.ForgeID = userForge.ForgeID
			forgeUser.ForgeRemoteID = userForge.ForgeRemoteID
			return &forgeUser
		}
	}
	if !primaryTokenFitsForge(user, forgeID) {
		// The primary token belongs to another forge, so it must not be used here.
		forgeUser.AccessToken = ""
		forgeUser.RefreshToken = ""
		forgeUser.Expiry = 0
	}

	return &forgeUser
}

// primaryTokenFitsForge reports whether the token stored on the user row may be
// sent to the forge with the given ID. A ForgeID of 0 comes from accounts created
// before multi-forge support, which only ever had one forge.
func primaryTokenFitsForge(u *model.User, forgeID int64) bool {
	return u.ForgeID == 0 || u.ForgeID == forgeID
}

func RepoUserForgeID(ctx context.Context, repoForgeID model.ForgeRemoteID) (*model.User, error) {
	_store, ok := store.TryFromContext(ctx)
	if !ok {
		return nil, errors.New("could not get store from context")
	}
	r, err := _store.GetRepoForgeID(repoForgeID)
	if err != nil {
		return nil, err
	}
	return RepoUser(ctx, r)
}
