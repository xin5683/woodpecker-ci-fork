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
	"context"
	"encoding/base32"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/rs/zerolog/log"
	"github.com/tink-crypto/tink-go/v2/subtle/random"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// The managed roles are the ones the identity providers set at sign-in.
func managedRoles() []string {
	roles := []string{}
	for _, p := range identityProviders() {
		roles = append(roles, p.ManagedRoles()...)
	}
	slices.Sort(roles)
	return slices.Compact(roles)
}

// ManagedRoles returns the roles set from identity provider groups, sorted and
// never nil; the web UI cannot assign them.
func ManagedRoles() []string { return managedRoles() }

// Assignable roles are the requested roles after validation. The request is
// authoritative, except that a role the identity provider manages can only be
// kept or removed: adding one the user does not already hold is rejected, so
// that an admin can still revoke a role assigned by hand before it was mapped.
func assignableRoles(current model.JSONSliceString, requested []string) (model.JSONSliceString, error) {
	roles, err := model.ParseRoles(requested)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	managed := managedRoles()
	for _, r := range roles {
		if slices.Contains(managed, string(r)) && !slices.Contains(current, string(r)) {
			return nil, huma.Error400BadRequest(fmt.Sprintf("role %s is managed by the identity provider", r))
		}
	}
	return model.RolesToStrings(roles), nil
}

type GetUsersInput struct {
	PaginationParams
}

type GetUsersOutput struct {
	Body []*model.User
}

func GetUsers(ctx context.Context, input *GetUsersInput) (*GetUsersOutput, error) {
	c := ginCtx(ctx)
	users, err := store.FromContext(c).GetUserList(&model.ListOptions{
		Page:    input.Page,
		PerPage: input.PerPage,
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Error getting user list", err)
	}
	return &GetUsersOutput{Body: users}, nil
}

type GetUserInput struct {
	Login string `path:"login" doc:"the user's login name"`
}

type GetUserOutput struct {
	Body *model.User
}

func GetUser(ctx context.Context, input *GetUserInput) (*GetUserOutput, error) {
	c := ginCtx(ctx)
	user, err := store.FromContext(c).GetUserLogin(input.Login)
	if err != nil {
		return nil, dbErr(err)
	}
	return &GetUserOutput{Body: user}, nil
}

type PatchUserBody struct {
	Email       string    `json:"email,omitempty" doc:"user email"`
	Avatar      string    `json:"avatar_url,omitempty" doc:"user avatar URL"`
	Admin       bool      `json:"admin,omitempty" doc:"whether user is admin"`
	Description string    `json:"description,omitempty" doc:"user description"`
	Timezone    string    `json:"timezone,omitempty" doc:"user timezone"`
	Roles       *[]string `json:"roles,omitempty" doc:"instance roles besides admin; omit to keep the current roles"`
}

type PatchUserInput struct {
	Login string `path:"login" doc:"the user's login name"`
	Body  PatchUserBody
}

type PatchUserOutput struct {
	Body *model.User
}

func PatchUser(ctx context.Context, input *PatchUserInput) (*PatchUserOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)

	user, err := _store.GetUserLogin(input.Login)
	if err != nil {
		return nil, dbErr(err)
	}

	// TODO: allow to change login (currently used as primary key)
	// TODO: disallow to change login, email, avatar if the user is using oauth
	user.Email = input.Body.Email
	user.Avatar = input.Body.Avatar
	user.Admin = input.Body.Admin
	user.Description = input.Body.Description
	user.Timezone = input.Body.Timezone

	if input.Body.Roles != nil {
		roles, err := assignableRoles(user.Roles, *input.Body.Roles)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(roles, user.Roles) {
			by := "unknown"
			if admin := session.User(c); admin != nil {
				by = admin.Login
			}
			log.Info().Str("old", strings.Join(user.Roles, ",")).Str("new", strings.Join(roles, ",")).Msgf("roles of %s changed by %s", user.Login, by)
		}
		user.Roles = roles
	}

	err = _store.UpdateUser(user)
	if err != nil {
		return nil, huma.Error409Conflict("conflict updating user")
	}

	return &PatchUserOutput{Body: user}, nil
}

type PostUserBody struct {
	Login         string   `json:"login" minLength:"1" doc:"user login name"`
	Email         string   `json:"email" doc:"user email"`
	Avatar        string   `json:"avatar_url,omitempty" doc:"user avatar URL"`
	Roles         []string `json:"roles,omitempty" doc:"instance roles besides admin"`
	ForgeRemoteID string   `json:"forge_remote_id,omitempty" minLength:"1" doc:"the user's id at the forge; links the user to that forge account at the first sign-in, also when registration is closed"`
	ForgeID       int64    `json:"forge_id,omitempty" minimum:"1" doc:"id of the forge forge_remote_id belongs to; defaults to the main forge and requires forge_remote_id"`
}

type PostUserInput struct {
	Body PostUserBody
}

type PostUserOutput struct {
	Body *model.User
}

// resolveForgeAccount validates the forge account an admin ties a new user to.
// Without a remote ID it returns a placeholder that matches no forge account.
// Whether the account already belongs to a user is checked when the user is
// created, in the same transaction.
func resolveForgeAccount(_store store.Store, forgeID int64, remoteID model.ForgeRemoteID) (int64, model.ForgeRemoteID, error) {
	if remoteID == "" {
		if forgeID != 0 {
			return 0, "", huma.Error400BadRequest("forge_id requires forge_remote_id")
		}
		return datastore.MainForgeID, "0", nil
	}
	if !remoteID.IsValid() {
		return 0, "", huma.Error400BadRequest("invalid forge_remote_id")
	}
	if forgeID == 0 {
		forgeID = datastore.MainForgeID
	}
	if _, err := _store.ForgeGet(forgeID); err != nil {
		if errors.Is(err, types.RecordNotExist) {
			return 0, "", huma.Error400BadRequest(fmt.Sprintf("forge %d does not exist", forgeID))
		}
		return 0, "", huma.Error500InternalServerError("Error getting forge", err)
	}
	return forgeID, remoteID, nil
}

func PostUser(ctx context.Context, input *PostUserInput) (*PostUserOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)
	user := &model.User{
		Login:  input.Body.Login,
		Email:  input.Body.Email,
		Avatar: input.Body.Avatar,
		Hash: base32.StdEncoding.EncodeToString(
			random.GetRandomBytes(32),
		),
	}
	roles, err := assignableRoles(nil, input.Body.Roles)
	if err != nil {
		return nil, err
	}
	user.Roles = roles
	if err := user.Validate(); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	user.ForgeID, user.ForgeRemoteID, err = resolveForgeAccount(_store, input.Body.ForgeID, model.ForgeRemoteID(input.Body.ForgeRemoteID))
	if err != nil {
		return nil, err
	}
	if !user.ForgeRemoteID.IsValid() {
		if err := _store.CreateUser(user); err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return &PostUserOutput{Body: user}, nil
	}

	// The login is not forge-verified, so the user gets no personal org until
	// the first sign-in, and a second user cannot claim the same account.
	switch err := _store.UserCreateForForgeAccount(user); {
	case errors.Is(err, types.ErrNameTaken):
		return nil, huma.Error409Conflict("the login already belongs to another user")
	case errors.Is(err, types.ErrForgeAccountTaken):
		return nil, huma.Error409Conflict("the forge account already belongs to another user")
	case err != nil:
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return &PostUserOutput{Body: user}, nil
}

type DeleteUserInput struct {
	Login string `path:"login" doc:"the user's login name"`
}

func DeleteUser(ctx context.Context, input *DeleteUserInput) (*struct{}, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)

	user, err := _store.GetUserLogin(input.Login)
	if err != nil {
		return nil, dbErr(err)
	}
	if err = _store.DeleteUser(user); err != nil {
		return nil, dbErr(err)
	}
	return nil, nil
}
