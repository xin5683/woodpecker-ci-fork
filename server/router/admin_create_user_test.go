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

package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	forge_mocks "codefloe.com/crowci/crow/v7/server/forge/mocks"
	forge_types "codefloe.com/crowci/crow/v7/server/forge/types"
	"codefloe.com/crowci/crow/v7/server/model"
	encrypted_store "codefloe.com/crowci/crow/v7/server/services/encryption/wrapper/store"
	services_mocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/services/permissions"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// The closedRegistrationFixture is a server with two forges and closed
// registration, behind the same store wrapper the server uses.
type closedRegistrationFixture struct {
	*scopeFixture
	adminToken string
	// The base store is the store without the encryption wrapper, which has
	// no key in these tests.
	base store.Store
}

func newClosedRegistrationFixture(t *testing.T) *closedRegistrationFixture {
	t.Helper()
	base, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, base.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = base.Close() })
	s := encrypted_store.NewCompositeStore(
		base,
		encrypted_store.NewSecretStore(base),
		encrypted_store.NewRegistryStore(base),
		encrypted_store.NewUserStore(base),
		encrypted_store.NewForgeStore(base),
		encrypted_store.NewUserForgeStore(base),
	)
	for id := range int64(2) {
		forge := &model.Forge{Type: model.ForgeTypeForgejo, URL: "https://forge" + strconv.FormatInt(id+1, 10) + ".example"}
		require.NoError(t, s.ForgeCreate(forge))
		require.Equal(t, id+1, forge.ID)
	}
	admin := &model.User{Login: "root", Hash: "root-hash", ForgeID: 1, ForgeRemoteID: "1", Admin: true}
	require.NoError(t, s.CreateUser(admin))

	previousServer, previousPermissions, previousManager := server.Config.Server, server.Config.Permissions, server.Config.Services.Manager
	t.Cleanup(func() {
		server.Config.Server, server.Config.Permissions, server.Config.Services.Manager = previousServer, previousPermissions, previousManager
	})
	server.Config.Server.JWTSecret = "jwt-secret"
	server.Config.Server.SessionExpires = time.Hour
	server.Config.Permissions.Open = false
	server.Config.Permissions.Orgs = permissions.NewOrgs(nil)
	server.Config.Permissions.Admins = permissions.NewAdmins(nil)

	f := &closedRegistrationFixture{scopeFixture: &scopeFixture{t: t, store: s, engine: loadAllRoutes(t, s), user: admin}, base: base}
	f.adminToken = f.mint(0, 0, model.ScopeAdminWrite)
	return f
}

func (f *closedRegistrationFixture) createUser(body string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.do(f.adminToken, http.MethodPost, "/api/v1/users", body)
}

// The signIn helper runs both legs of the forge OAuth flow for an account and returns where
// the browser ends up and whether it got a session.
func (f *closedRegistrationFixture) signIn(account model.User) (location string, session bool) {
	f.t.Helper()
	driver := forge_mocks.NewMockForge(f.t)
	driver.On("Login", mock.Anything, mock.Anything).Return(
		func(_ context.Context, req *forge_types.OAuthRequest) (*model.User, string, error) {
			if req.Code == "" {
				return nil, "https://forge.example/oauth?state=" + url.QueryEscape(req.State), nil
			}
			return &account, "", nil
		})
	driver.On("Repos", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	manager := services_mocks.NewMockManager(f.t)
	manager.On("ForgeByID", account.ForgeID).Return(driver, nil)
	server.Config.Services.Manager = manager

	start := httptest.NewRecorder()
	f.engine.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/authorize?forge_id="+strconv.FormatInt(account.ForgeID, 10), nil))
	require.Equal(f.t, http.StatusSeeOther, start.Code)
	authorize, err := url.Parse(start.Header().Get("Location"))
	require.NoError(f.t, err)
	require.NotEmpty(f.t, authorize.Query().Get("state"))

	callback := httptest.NewRequest(http.MethodGet, "/authorize?code=code&state="+url.QueryEscape(authorize.Query().Get("state")), nil)
	for _, cookie := range start.Result().Cookies() {
		callback.AddCookie(cookie)
	}
	done := httptest.NewRecorder()
	f.engine.ServeHTTP(done, callback)
	require.Equal(f.t, http.StatusSeeOther, done.Code)
	for _, cookie := range done.Result().Cookies() {
		session = session || cookie.Name == "user_sess" && cookie.Value != ""
	}
	return done.Header().Get("Location"), session
}

func TestAdminCreatedUserSignsInWithClosedRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const registrationClosed = "/login?error=registration_closed"

	for _, tc := range []struct {
		name    string
		body    string
		forgeID int64
	}{
		{"main forge by default", `{"login":"bob","email":"","forge_remote_id":"42"}`, 1},
		{"main forge by id", `{"login":"bob","email":"","forge_remote_id":"42","forge_id":1}`, 1},
		{"other forge", `{"login":"bob","email":"","forge_remote_id":"42","forge_id":2}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosedRegistrationFixture(t)
			w := f.createUser(tc.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			created, err := f.store.GetUserLogin("bob")
			require.NoError(t, err)

			// Neither the same ID on the other forge nor the same login with
			// another ID may reach the prepared account.
			for _, stranger := range []model.User{
				{Login: "mallory", ForgeID: 3 - tc.forgeID, ForgeRemoteID: "42"},
				{Login: "bob", ForgeID: 3 - tc.forgeID, ForgeRemoteID: "42"},
				{Login: "bob", ForgeID: tc.forgeID, ForgeRemoteID: "43"},
			} {
				location, session := f.signIn(stranger)
				assert.Equal(t, registrationClosed, location)
				assert.False(t, session)
			}
			forges, err := f.store.UserForgeList(created.ID)
			require.NoError(t, err)
			require.Empty(t, forges)

			account := model.User{Login: "bob", Email: "bob@example.com", ForgeID: tc.forgeID, ForgeRemoteID: "42", AccessToken: "access"}
			// The second sign-in goes through the link the first one created.
			for range 2 {
				location, session := f.signIn(account)
				assert.Equal(t, "/", location)
				assert.True(t, session)
			}

			link, err := f.store.UserForgeGetByRemoteID(tc.forgeID, "42")
			require.NoError(t, err)
			assert.Equal(t, created.ID, link.UserID)
			assert.True(t, link.IsPrimary)
			user, err := f.store.GetUser(created.ID)
			require.NoError(t, err)
			assert.Equal(t, link.ID, user.PrimaryForgeID)
			assert.Equal(t, "bob@example.com", user.Email)
			assert.False(t, user.Admin)
		})
	}

	t.Run("without a remote id", func(t *testing.T) {
		f := newClosedRegistrationFixture(t)
		// The placeholder ID of these users is shared, not claimed.
		for _, login := range []string{"bob", "carol"} {
			w := f.createUser(`{"login":"` + login + `","email":""}`)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			user, err := f.store.GetUserLogin(login)
			require.NoError(t, err)
			assert.Equal(t, int64(1), user.ForgeID)
			assert.Equal(t, model.ForgeRemoteID("0"), user.ForgeRemoteID)
		}
		location, session := f.signIn(model.User{Login: "bob", ForgeID: 1, ForgeRemoteID: "42"})
		assert.Equal(t, registrationClosed, location)
		assert.False(t, session)
	})
}

func TestAdminCreatedUserForgeAccountChecks(t *testing.T) {
	f := newClosedRegistrationFixture(t)
	// This account is only known by its legacy `users` row.
	require.NoError(t, f.store.CreateUser(&model.User{Login: "legacy", Hash: "legacy-hash", ForgeID: 1, ForgeRemoteID: "10"}))
	// Rows without a forge ID belong to the main forge.
	require.NoError(t, f.store.CreateUser(&model.User{Login: "ancient", Hash: "ancient-hash", ForgeRemoteID: "11"}))
	// An additionally linked forge account is only in `user_forges`.
	linked := &model.User{Login: "linked", Hash: "linked-hash", ForgeID: 1, ForgeRemoteID: "12"}
	require.NoError(t, f.store.CreateUser(linked))
	require.NoError(t, f.store.UserForgeCreate(&model.UserForge{UserID: linked.ID, ForgeID: 2, ForgeRemoteID: "20"}))

	for _, tc := range []struct {
		name   string
		fields string
		status int
	}{
		{"claimed in users", `"forge_remote_id":"10"`, http.StatusConflict},
		{"claimed in users without forge id", `"forge_remote_id":"11"`, http.StatusConflict},
		{"claimed in user_forges", `"forge_remote_id":"20","forge_id":2`, http.StatusConflict},
		{"users claim on another forge", `"forge_remote_id":"10","forge_id":2`, http.StatusOK},
		{"user_forges claim on another forge", `"forge_remote_id":"20","forge_id":1`, http.StatusOK},
		{"unknown forge", `"forge_remote_id":"42","forge_id":3`, http.StatusBadRequest},
		{"forge without remote id", `"forge_id":2`, http.StatusBadRequest},
		{"placeholder remote id", `"forge_remote_id":"0"`, http.StatusBadRequest},
		{"empty remote id", `"forge_remote_id":""`, http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.createUser(`{"login":"bob","email":"",` + tc.fields + `}`)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			user, err := f.store.GetUserLogin("bob")
			if tc.status != http.StatusOK {
				assert.ErrorIs(t, err, types.RecordNotExist)
				return
			}
			require.NoError(t, err)
			require.NoError(t, f.store.DeleteUser(user))
		})
	}
}

// The login an admin chooses is not forge-verified, so it must never bind the
// user to an existing org of that name: whoever owns the forge account would
// become the owner of that org and its secrets.
func TestAdminCreatedUserDoesNotAdoptOrgByLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newClosedRegistrationFixture(t)
	team := &model.Org{Name: "acme", ForgeID: 1}
	require.NoError(t, f.store.OrgCreate(team))
	require.NoError(t, f.base.SecretCreate(&model.Secret{OrgID: team.ID, Name: "deploy_key", Value: "secret", Events: []model.WebhookEvent{model.EventPush}}))

	w := f.createUser(`{"login":"acme","email":"","forge_remote_id":"42"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	created, err := f.store.GetUserLogin("acme")
	require.NoError(t, err)
	assert.Zero(t, created.OrgID)

	// The account belongs to bob, not to the acme team. Sign in twice, as the
	// second sign-in renames a personal org to the login.
	account := model.User{Login: "bob", ForgeID: 1, ForgeRemoteID: "42", AccessToken: "access"}
	for range 2 {
		location, session := f.signIn(account)
		require.Equal(t, "/", location)
		require.True(t, session)
	}

	user, err := f.store.GetUser(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "bob", user.Login)
	require.NotZero(t, user.OrgID)
	assert.NotEqual(t, team.ID, user.OrgID)
	personal, err := f.store.OrgGet(user.OrgID)
	require.NoError(t, err)
	assert.Equal(t, "bob", personal.Name)
	assert.Equal(t, int64(1), personal.ForgeID)
	assert.True(t, personal.IsUser)

	team, err = f.store.OrgGet(team.ID)
	require.NoError(t, err)
	assert.Equal(t, "acme", team.Name)
	assert.False(t, team.IsUser)
}

// The first sign-in adopts the org of the forge login, as a normal
// registration does, because that name is forge-verified.
func TestAdminCreatedUserAdoptsOrgOfForgeLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newClosedRegistrationFixture(t)
	namespace := &model.Org{Name: "bob", ForgeID: 1, IsUser: true}
	require.NoError(t, f.store.OrgCreate(namespace))

	w := f.createUser(`{"login":"robert","email":"","forge_remote_id":"42"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	location, session := f.signIn(model.User{Login: "bob", ForgeID: 1, ForgeRemoteID: "42", AccessToken: "access"})
	require.Equal(t, "/", location)
	require.True(t, session)

	user, err := f.store.GetUserLogin("bob")
	require.NoError(t, err)
	assert.Equal(t, namespace.ID, user.OrgID)
}

func TestAdminCreatedUserForgeLoginTaken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newClosedRegistrationFixture(t)
	require.NoError(t, f.store.CreateUser(&model.User{Login: "carol", Hash: "carol-hash", ForgeID: 1, ForgeRemoteID: "7"}))

	w := f.createUser(`{"login":"bob","email":"","forge_remote_id":"42"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	created, err := f.store.GetUserLogin("bob")
	require.NoError(t, err)

	// The forge account is named like another Crow user, so the login cannot
	// be copied. The sign-in is refused before anything is linked.
	location, session := f.signIn(model.User{Login: "carol", ForgeID: 1, ForgeRemoteID: "42", AccessToken: "access"})
	assert.Equal(t, "/login?error=login_taken", location)
	assert.False(t, session)
	forges, err := f.store.UserForgeList(created.ID)
	require.NoError(t, err)
	assert.Empty(t, forges)
}

func TestAdminCreatedUserLoginTaken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newClosedRegistrationFixture(t)
	w := f.createUser(`{"login":"ROOT","email":"","forge_remote_id":"42"}`)
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
}

// A user an admin tied to a forge account has no org until the first sign-in.
// Deleting it must not delete what org ID 0 stands for: global secrets.
func TestDeleteAdminCreatedUserKeepsGlobalSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newClosedRegistrationFixture(t)
	require.NoError(t, f.base.SecretCreate(&model.Secret{Name: "global", Value: "secret", Events: []model.WebhookEvent{model.EventPush}}))

	w := f.createUser(`{"login":"bob","email":"","forge_remote_id":"42"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.do(f.adminToken, http.MethodDelete, "/api/v1/users/bob", "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

	_, err := f.store.GetUserLogin("bob")
	require.ErrorIs(t, err, types.RecordNotExist)
	_, err = f.base.GlobalSecretFind("global")
	assert.NoError(t, err)
}
