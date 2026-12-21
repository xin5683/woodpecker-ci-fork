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
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/auth/ratelimit"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

// appLoginVerifier is a valid code verifier, and appLoginVerifierChallenge its S256 challenge.
const appLoginVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

var appLoginVerifierChallenge = appLoginChallenge(appLoginVerifier)

// appLoginFixture is a migrated in-memory database with the user jane.
type appLoginFixture struct {
	store store.Store
	user  *model.User
	// now is the clock of the handlers.
	now time.Time
}

// newAppLoginFixture gives each test an empty database, a fresh limiter and a
// clock it can move.
func newAppLoginFixture(t *testing.T) *appLoginFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, s.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = s.Close() })

	user := &model.User{Login: "jane", Hash: "jane-hash", ForgeID: 1, ForgeRemoteID: "1"}
	require.NoError(t, s.CreateUser(user))

	f := &appLoginFixture{store: s, user: user, now: time.Now()}
	origLimiter, origNow := appLoginIPLimiter, appLoginNow
	appLoginIPLimiter = ratelimit.New(appLoginIPMaxFailures, appLoginLimitWindow, appLoginLimitWindow)
	appLoginNow = func() time.Time { return f.now }
	t.Cleanup(func() { appLoginIPLimiter, appLoginNow = origLimiter, origNow })
	return f
}

// pending counts the codes that have not expired.
func (f *appLoginFixture) pending(t *testing.T) int64 {
	t.Helper()
	all, _, err := f.store.AppLoginCodeCount(f.user.ID, f.now.Unix())
	require.NoError(t, err)
	return all
}

// create calls PostAppLoginCode as user.
func (f *appLoginFixture) create(t *testing.T, user *model.User, challenge, device string) (string, error) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("user", user)
	c.Set("store", f.store)
	out, err := PostAppLoginCode(testCtx(c), &PostAppLoginCodeInput{Body: AppLoginCodeRequest{CodeChallenge: challenge, Device: device}})
	if err != nil {
		return "", err
	}
	return out.Body.Code, nil
}

// exchange calls PostAppLoginToken.
func (f *appLoginFixture) exchange(t *testing.T, code, verifier string) (*PostAppLoginTokenOutput, error) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/app-login/token", nil)
	c.Set("store", f.store)
	return PostAppLoginToken(testCtx(c), &PostAppLoginTokenInput{Body: AppLoginTokenRequest{Code: code, CodeVerifier: verifier}})
}

// tokens lists the access tokens of jane.
func (f *appLoginFixture) tokens(t *testing.T) []*model.AccessToken {
	t.Helper()
	tokens, err := f.store.AccessTokenList(f.user.ID, &model.ListOptions{All: true})
	require.NoError(t, err)
	return tokens
}

func TestPostAppLoginCode(t *testing.T) {
	tests := []struct {
		name       string
		challenge  string
		wantStatus int
	}{
		{name: "valid challenge", challenge: appLoginVerifierChallenge},
		{name: "empty challenge", challenge: "", wantStatus: http.StatusBadRequest},
		{name: "padded challenge", challenge: appLoginVerifierChallenge + "=", wantStatus: http.StatusBadRequest},
		{name: "plain verifier as challenge", challenge: "short", wantStatus: http.StatusBadRequest},
		{name: "standard base64 alphabet", challenge: strings.Repeat("+", 43), wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAppLoginFixture(t)
			code, err := f.create(t, f.user, tt.challenge, "iPhone")
			if tt.wantStatus != 0 {
				assert.Equal(t, tt.wantStatus, statusOf(t, err))
				assert.Zero(t, f.pending(t))
				return
			}
			require.NoError(t, err)
			// 32 random bytes, unpadded base64url.
			assert.Len(t, code, 43)
			assert.EqualValues(t, 1, f.pending(t))
			// Only the hash of the code is stored.
			_, err = f.store.AppLoginCodeConsume(code, f.now.Unix())
			assert.Error(t, err)
		})
	}

	t.Run("an access token cannot create a code", func(t *testing.T) {
		f := newAppLoginFixture(t)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("user", f.user)
		c.Set("store", f.store)
		c.Set("access_token", &model.AccessToken{ID: 1, UserID: f.user.ID, Scopes: []string{string(model.ScopeUserWrite)}})
		_, err := PostAppLoginCode(testCtx(c), &PostAppLoginCodeInput{Body: AppLoginCodeRequest{CodeChallenge: appLoginVerifierChallenge}})
		assert.Equal(t, http.StatusForbidden, statusOf(t, err))
	})

	t.Run("pending codes per user are limited", func(t *testing.T) {
		f := newAppLoginFixture(t)
		for range appLoginMaxPendingPerUser {
			_, err := f.create(t, f.user, appLoginVerifierChallenge, "iPhone")
			require.NoError(t, err)
		}
		_, err := f.create(t, f.user, appLoginVerifierChallenge, "iPhone")
		assert.Equal(t, http.StatusTooManyRequests, statusOf(t, err))
		// Another user is not affected.
		_, err = f.create(t, &model.User{ID: f.user.ID + 1, Login: "joe"}, appLoginVerifierChallenge, "iPhone")
		require.NoError(t, err)

		// Expired codes do not count, and creating a code removes them.
		f.now = f.now.Add(appLoginCodeTTL)
		_, err = f.create(t, f.user, appLoginVerifierChallenge, "iPhone")
		require.NoError(t, err)
		all, _, err := f.store.AppLoginCodeCount(f.user.ID, 0)
		require.NoError(t, err)
		assert.EqualValues(t, 1, all)
	})
}

func TestPostAppLoginToken(t *testing.T) {
	tests := []struct {
		name string
		// age moves the clock forward between creation and exchange.
		age        time.Duration
		verifier   string
		reuse      bool
		badCode    bool
		wantStatus int
	}{
		{name: "exchange succeeds", verifier: appLoginVerifier},
		{name: "code just within its lifetime", age: appLoginCodeTTL - time.Second, verifier: appLoginVerifier},
		{name: "wrong verifier", verifier: strings.Repeat("a", 43), wantStatus: http.StatusBadRequest},
		{name: "verifier too short", verifier: "abc", wantStatus: http.StatusBadRequest},
		{name: "expired code", age: appLoginCodeTTL + time.Second, verifier: appLoginVerifier, wantStatus: http.StatusBadRequest},
		{name: "reused code", verifier: appLoginVerifier, reuse: true, wantStatus: http.StatusBadRequest},
		{name: "unknown code", verifier: appLoginVerifier, badCode: true, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAppLoginFixture(t)
			code, err := f.create(t, f.user, appLoginVerifierChallenge, " Jane's\niPhone ")
			require.NoError(t, err)
			f.now = f.now.Add(tt.age)
			if tt.badCode {
				code = strings.Repeat("x", 43)
			}

			if tt.reuse {
				_, err := f.exchange(t, code, appLoginVerifier)
				require.NoError(t, err)
			}

			out, err := f.exchange(t, code, tt.verifier)
			// The code is gone after any attempt with it.
			if !tt.badCode {
				all, _, err := f.store.AppLoginCodeCount(f.user.ID, 0)
				require.NoError(t, err)
				assert.Zero(t, all)
			}
			if tt.wantStatus != 0 {
				assert.Equal(t, tt.wantStatus, statusOf(t, err))
				wantTokens := 0
				if tt.reuse {
					wantTokens = 1
				}
				assert.Len(t, f.tokens(t), wantTokens)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "jane", out.Body.Login)
			assert.NotEmpty(t, out.Body.Token)

			tokens := f.tokens(t)
			require.Len(t, tokens, 1)
			at := tokens[0]
			assert.Equal(t, "Crow mobile: Jane's iPhone", at.Name)
			assert.Equal(t, []string{"repo:read", "repo:write", "repo:admin", "user:read"}, []string(at.Scopes))
			assert.Equal(t, f.user.ID, at.UserID)
			assert.Zero(t, at.OrgID)
			assert.Zero(t, at.RepoID)
		})
	}

	t.Run("concurrent exchanges of one code issue one token", func(t *testing.T) {
		f := newAppLoginFixture(t)
		code, err := f.create(t, f.user, appLoginVerifierChallenge, "iPhone")
		require.NoError(t, err)

		const callers = 8
		var (
			wg       sync.WaitGroup
			mu       sync.Mutex
			ok       int
			statuses []int
		)
		for range callers {
			wg.Go(func() {
				_, err := f.exchange(t, code, appLoginVerifier)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					ok++
					return
				}
				statuses = append(statuses, statusOf(t, err))
			})
		}
		wg.Wait()

		assert.Equal(t, 1, ok)
		for _, status := range statuses {
			assert.Equal(t, http.StatusBadRequest, status)
		}
		assert.Len(t, f.tokens(t), 1)
	})

	t.Run("failed exchanges are rate limited per IP", func(t *testing.T) {
		f := newAppLoginFixture(t)
		for range appLoginIPMaxFailures {
			_, err := f.exchange(t, "guess", appLoginVerifier)
			require.Equal(t, http.StatusBadRequest, statusOf(t, err))
		}
		_, err := f.exchange(t, "guess", appLoginVerifier)
		assert.Equal(t, http.StatusTooManyRequests, statusOf(t, err))
	})
}

func TestCleanAppLoginDevice(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"iPhone", "iPhone"},
		{"  iPad\t", "iPad"},
		{"", "unknown device"},
		{"Jane's\niPhone", "Jane's iPhone"},
		{"\x00\x01", "unknown device"},
		// é is two bytes, so 32 fit.
		{strings.Repeat("é", 100), strings.Repeat("é", appLoginMaxDeviceLen/2)},
		{"a" + strings.Repeat("é", 100), "a" + strings.Repeat("é", (appLoginMaxDeviceLen-1)/2)},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, cleanAppLoginDevice(tt.in))
	}
	// The longest device name still makes a valid token name.
	at := &model.AccessToken{Name: appLoginTokenPrefix + cleanAppLoginDevice(strings.Repeat("é", 100)), Scopes: appLoginScopes}
	assert.NoError(t, at.Validate(&model.User{ID: 1, Login: "jane"}))
}
