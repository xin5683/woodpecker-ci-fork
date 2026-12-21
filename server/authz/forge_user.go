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

package authz

import (
	"context"
	"errors"

	"codefloe.com/crowci/crow/v7/server/forge"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
)

// ErrForgeTokenExpired is returned when the user's token for the repo's forge
// is missing, or has expired and cannot be refreshed. The user must log in
// with that forge again.
var ErrForgeTokenExpired = errors.New("forge token expired and could not be refreshed")

// forgeUserFor returns a copy of user that carries the credentials from uf,
// the user's link to the repo's forge, refreshed if they are about to expire.
// Membership checks must query the forge with this user, never with the token
// on the users row: that one may be empty or belong to another forge.
func forgeUserFor(ctx context.Context, f forge.Forge, s store.Store, user *model.User, uf *model.UserForge) (*model.User, error) {
	forgeUser := *user
	forgeUser.AccessToken = uf.AccessToken
	forgeUser.RefreshToken = uf.RefreshToken
	forgeUser.Expiry = uf.Expiry
	forgeUser.ForgeID = uf.ForgeID
	forgeUser.ForgeRemoteID = uf.ForgeRemoteID

	if err := forge.RefreshUserForge(ctx, f, s, &forgeUser, uf.ForgeID); err != nil {
		return nil, errors.Join(ErrForgeTokenExpired, err)
	}
	if forgeUser.AccessToken == "" {
		return nil, ErrForgeTokenExpired
	}
	return &forgeUser, nil
}
