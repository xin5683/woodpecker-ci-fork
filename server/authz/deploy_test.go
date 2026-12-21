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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	"codefloe.com/crowci/crow/v7/server/model"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func deployRepo(team string) *model.Repo {
	return &model.Repo{ID: 10, ForgeID: 100, FullName: "acme/app", AllowDeploy: true, DeployTeam: team}
}

func linkedForge() *model.UserForge {
	return &model.UserForge{UserID: 1, ForgeID: 100, ForgeLogin: "alice", AccessToken: "forge-token"}
}

// tokenIs matches the user passed to the forge by the token CanDeploy should
// have taken from user_forges.
func tokenIs(token string) any {
	return mock.MatchedBy(func(u *model.User) bool { return u.AccessToken == token })
}

func TestCanDeploy_Disabled(t *testing.T) {
	repo := deployRepo("")
	repo.AllowDeploy = false

	ok, reason, err := CanDeploy(t.Context(), store_mocks.NewMockStore(t), services_mocks.NewMockManager(t), &model.User{ID: 1}, repo)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Contains(t, reason, "disabled")
}

func TestCanDeploy_NoTeamAllows(t *testing.T) {
	ok, _, err := CanDeploy(t.Context(), store_mocks.NewMockStore(t), services_mocks.NewMockManager(t), &model.User{ID: 1}, deployRepo(" "))
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestCanDeploy_NoLinkedForgeDenies(t *testing.T) {
	st := store_mocks.NewMockStore(t)
	st.On("UserForgeGet", int64(1), int64(100)).Return(nil, types.RecordNotExist)

	ok, reason, err := CanDeploy(t.Context(), st, services_mocks.NewMockManager(t), &model.User{ID: 1}, deployRepo("acme"))
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Contains(t, reason, "no linked account")
}

func TestCanDeploy_TeamPath(t *testing.T) {
	tests := []struct {
		name        string
		memberships []*model.TeamMembership
		want        bool
	}{
		{"member", []*model.TeamMembership{{Org: "acme", Team: "Deployers"}}, true},
		{"other team in same org", []*model.TeamMembership{{Org: "acme", Team: "devs"}}, false},
		{"same team name in other org", []*model.TeamMembership{{Org: "evil", Team: "deployers"}}, false},
		{"no memberships", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := store_mocks.NewMockStore(t)
			fmgr := services_mocks.NewMockManager(t)
			frg := forge_mocks.NewMockForge(t)
			repo := deployRepo("acme/deployers")

			st.On("UserForgeGet", int64(1), int64(100)).Return(linkedForge(), nil)
			fmgr.On("ForgeFromRepo", repo).Return(frg, nil)
			frg.On("TeamMemberships", mock.Anything, tokenIs("forge-token")).Return(tt.memberships, nil)

			ok, reason, err := CanDeploy(t.Context(), st, fmgr, &model.User{ID: 1, AccessToken: "stale"}, repo)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ok)
			if !tt.want {
				assert.Contains(t, reason, `team "acme/deployers"`)
			}
		})
	}
}

func TestCanDeploy_BareOrgKeepsOrgMembership(t *testing.T) {
	tests := []struct {
		name string
		orgs []*model.Team
		want bool
	}{
		{"member", []*model.Team{{Login: "ACME"}}, true},
		{"not a member", []*model.Team{{Login: "other"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := store_mocks.NewMockStore(t)
			fmgr := services_mocks.NewMockManager(t)
			frg := forge_mocks.NewMockForge(t)
			repo := deployRepo("acme")

			st.On("UserForgeGet", int64(1), int64(100)).Return(linkedForge(), nil)
			fmgr.On("ForgeFromRepo", repo).Return(frg, nil)
			frg.On("Teams", mock.Anything, tokenIs("forge-token")).Return(tt.orgs, nil)

			ok, _, err := CanDeploy(t.Context(), st, fmgr, &model.User{ID: 1}, repo)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ok)
		})
	}
}

func TestCanDeploy_ForgeErrorIsReturned(t *testing.T) {
	st := store_mocks.NewMockStore(t)
	fmgr := services_mocks.NewMockManager(t)
	frg := forge_mocks.NewMockForge(t)
	repo := deployRepo("acme/deployers")

	st.On("UserForgeGet", int64(1), int64(100)).Return(linkedForge(), nil)
	fmgr.On("ForgeFromRepo", repo).Return(frg, nil)
	frg.On("TeamMemberships", mock.Anything, mock.Anything).Return(nil, errors.New("boom"))

	ok, _, err := CanDeploy(t.Context(), st, fmgr, &model.User{ID: 1}, repo)
	assert.Error(t, err)
	assert.False(t, ok)
}

func TestCanDeploy_MissingForgeTokenAsksForLogin(t *testing.T) {
	st := store_mocks.NewMockStore(t)
	fmgr := services_mocks.NewMockManager(t)
	frg := forge_mocks.NewMockForge(t)
	repo := deployRepo("acme")

	uf := linkedForge()
	uf.AccessToken = ""
	st.On("UserForgeGet", int64(1), int64(100)).Return(uf, nil)
	fmgr.On("ForgeFromRepo", repo).Return(frg, nil)

	ok, _, err := CanDeploy(t.Context(), st, fmgr, &model.User{ID: 1, AccessToken: "other-forge-token"}, repo)
	require.ErrorIs(t, err, ErrForgeTokenExpired)
	assert.False(t, ok)
}

func TestCanDeploy_DatabaseErrorIsReturned(t *testing.T) {
	st := store_mocks.NewMockStore(t)
	st.On("UserForgeGet", int64(1), int64(100)).Return(nil, errors.New("connection refused"))

	ok, _, err := CanDeploy(t.Context(), st, services_mocks.NewMockManager(t), &model.User{ID: 1}, deployRepo("acme"))
	assert.Error(t, err)
	assert.False(t, ok)
}

func TestCanDeploy_NoTeamSupportExplainsWhy(t *testing.T) {
	st := store_mocks.NewMockStore(t)
	fmgr := services_mocks.NewMockManager(t)
	frg := forge_mocks.NewMockForge(t)
	repo := deployRepo("acme/deployers")

	st.On("UserForgeGet", int64(1), int64(100)).Return(linkedForge(), nil)
	fmgr.On("ForgeFromRepo", repo).Return(frg, nil)
	frg.On("TeamMemberships", mock.Anything, mock.Anything).Return(nil, nil)

	ok, reason, err := CanDeploy(t.Context(), st, fmgr, &model.User{ID: 1}, repo)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Contains(t, reason, "no team memberships found")
}

func TestCanDeployAsForgeSender(t *testing.T) {
	t.Run("no team needs no user lookup", func(t *testing.T) {
		ok, _, err := CanDeployAsForgeSender(t.Context(), store_mocks.NewMockStore(t), services_mocks.NewMockManager(t), "", deployRepo(""))
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("disabled denies without lookup", func(t *testing.T) {
		repo := deployRepo("acme")
		repo.AllowDeploy = false
		ok, _, err := CanDeployAsForgeSender(t.Context(), store_mocks.NewMockStore(t), services_mocks.NewMockManager(t), "42", repo)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("missing sender ID denies", func(t *testing.T) {
		ok, _, err := CanDeployAsForgeSender(t.Context(), store_mocks.NewMockStore(t), services_mocks.NewMockManager(t), "", deployRepo("acme"))
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("unlinked sender denies", func(t *testing.T) {
		st := store_mocks.NewMockStore(t)
		st.On("UserForgeGetByRemoteID", int64(100), model.ForgeRemoteID("42")).Return(nil, types.RecordNotExist)

		ok, reason, err := CanDeployAsForgeSender(t.Context(), st, services_mocks.NewMockManager(t), "42", deployRepo("acme"))
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Contains(t, reason, "no linked Crow account")
	})

	t.Run("linked sender is checked", func(t *testing.T) {
		st := store_mocks.NewMockStore(t)
		fmgr := services_mocks.NewMockManager(t)
		frg := forge_mocks.NewMockForge(t)
		repo := deployRepo("acme")

		st.On("UserForgeGetByRemoteID", int64(100), model.ForgeRemoteID("42")).Return(linkedForge(), nil)
		st.On("GetUser", int64(1)).Return(&model.User{ID: 1}, nil)
		st.On("UserForgeGet", int64(1), int64(100)).Return(linkedForge(), nil)
		fmgr.On("ForgeFromRepo", repo).Return(frg, nil)
		frg.On("Teams", mock.Anything, mock.Anything).Return([]*model.Team{{Login: "acme"}}, nil)

		ok, _, err := CanDeployAsForgeSender(t.Context(), st, fmgr, "42", repo)
		require.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestValidateDeployTeam(t *testing.T) {
	for _, valid := range []string{"", " ", "acme", "acme/deployers", "parent/sub/team"} {
		assert.NoError(t, ValidateDeployTeam(valid), valid)
	}
	for _, invalid := range []string{"acme/", "/team", "a//b", "acme/ "} {
		assert.Error(t, ValidateDeployTeam(invalid), invalid)
	}
}
