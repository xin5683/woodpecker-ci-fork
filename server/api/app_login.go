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
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/rs/zerolog/log"
	"github.com/tink-crypto/tink-go/v2/subtle/random"

	"codefloe.com/crowci/crow/v7/server/auth/ratelimit"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// The mobile app signs in through the browser with a PKCE-style flow: the web
// UI creates a one-time code for the signed-in user (PostAppLoginCode), and
// the app trades it together with the code verifier for an access token
// (PostAppLoginToken). Pending codes live in the database, keyed by their
// SHA-256, so any server replica can redeem them.

const (
	// A code can be exchanged for this long.
	appLoginCodeTTL = 5 * time.Minute
	// The pending codes of all users are bounded by this.
	appLoginMaxPending = 10000
	// The pending codes of one user are bounded by this.
	appLoginMaxPendingPerUser = 20
	// The device name is cut to this many bytes, so the token name stays
	// within the access token name limit of 100 bytes.
	appLoginMaxDeviceLen = 64
	// The name of every token the app receives starts with this.
	appLoginTokenPrefix = "Crow mobile: "

	// Failed exchanges allowed per client IP within appLoginLimitWindow.
	appLoginIPMaxFailures = 20
	appLoginLimitWindow   = 15 * time.Minute

	errAppLoginInvalidGrant = "invalid_grant"
)

// appLoginScopes are the scopes of a token issued to the mobile app.
var appLoginScopes = []string{
	string(model.ScopeRepoRead),
	string(model.ScopeRepoWrite),
	string(model.ScopeRepoAdmin),
	string(model.ScopeUserRead),
}

// A code challenge is the unpadded base64url SHA-256 of the verifier, and a
// verifier is 43 to 128 unreserved characters (RFC 7636).
var (
	appLoginChallengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	appLoginVerifierPattern  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// appLoginIPLimiter limits failed code exchanges per client IP. Replaceable in tests.
var appLoginIPLimiter = ratelimit.New(appLoginIPMaxFailures, appLoginLimitWindow, appLoginLimitWindow)

// appLoginNow is the clock of code creation and expiry. Replaceable in tests.
var appLoginNow = time.Now

// appLoginCodeHash is the key a code is stored under.
func appLoginCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// appLoginChallenge returns the S256 code challenge of verifier.
func appLoginChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// cleanAppLoginDevice turns control characters into spaces, collapses
// whitespace and cuts the name to appLoginMaxDeviceLen bytes on a rune
// boundary.
func cleanAppLoginDevice(device string) string {
	device = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, device)
	device = strings.Join(strings.Fields(device), " ")
	if len(device) > appLoginMaxDeviceLen {
		cut := appLoginMaxDeviceLen
		for cut > 0 && !utf8.RuneStart(device[cut]) {
			cut--
		}
		device = strings.TrimSpace(device[:cut])
	}
	if device == "" {
		return "unknown device"
	}
	return device
}

// AppLoginCodeRequest is the request body for creating an app sign-in code.
type AppLoginCodeRequest struct {
	CodeChallenge string `json:"code_challenge" doc:"unpadded base64url SHA-256 of the app's code verifier"`
	Device        string `json:"device" maxLength:"256" doc:"name of the device signing in"`
}

// AppLoginCodeResponse holds the one-time code the app exchanges for a token.
type AppLoginCodeResponse struct {
	Code string `json:"code" doc:"one-time code, valid for five minutes"`
}

type PostAppLoginCodeInput struct {
	Body AppLoginCodeRequest
}

type PostAppLoginCodeOutput struct {
	Body AppLoginCodeResponse
}

// PostAppLoginCode creates a one-time code the mobile app exchanges for an
// access token of the signed-in user. Only a browser session may create one.
func PostAppLoginCode(ctx context.Context, input *PostAppLoginCodeInput) (*PostAppLoginCodeOutput, error) {
	c := ginCtx(ctx)
	user := session.User(c)
	if session.AccessToken(c) != nil {
		return nil, huma.Error403Forbidden("Access tokens cannot sign in the app")
	}
	if !appLoginChallengePattern.MatchString(input.Body.CodeChallenge) {
		return nil, huma.Error400BadRequest("code_challenge must be the unpadded base64url SHA-256 of the code verifier")
	}

	_store := store.FromContext(c)
	now := appLoginNow().Unix()

	// Expired codes are dropped whenever a new one is created.
	if err := _store.AppLoginCodeDeleteExpired(now); err != nil {
		log.Error().Err(err).Msg("could not delete expired app sign-in codes")
	}
	all, ofUser, err := _store.AppLoginCodeCount(user.ID, now)
	if err != nil {
		return nil, huma.Error500InternalServerError("Error creating app sign-in code", err)
	}
	if all >= appLoginMaxPending || ofUser >= appLoginMaxPendingPerUser {
		return nil, huma.Error429TooManyRequests("Too many pending app sign-ins, try again in a few minutes")
	}

	code := base64.RawURLEncoding.EncodeToString(random.GetRandomBytes(32))
	if err := _store.AppLoginCodeCreate(&model.AppLoginCode{
		CodeHash:      appLoginCodeHash(code),
		UserID:        user.ID,
		CodeChallenge: input.Body.CodeChallenge,
		Device:        cleanAppLoginDevice(input.Body.Device),
		Expires:       now + int64(appLoginCodeTTL/time.Second),
		Created:       now,
	}); err != nil {
		return nil, huma.Error500InternalServerError("Error creating app sign-in code", err)
	}
	return &PostAppLoginCodeOutput{Body: AppLoginCodeResponse{Code: code}}, nil
}

// AppLoginTokenRequest is the request body for exchanging an app sign-in code.
type AppLoginTokenRequest struct {
	Code         string `json:"code" maxLength:"256" doc:"one-time code from the web UI"`
	CodeVerifier string `json:"code_verifier" maxLength:"256" doc:"code verifier the challenge was derived from"`
}

// AppLoginTokenResponse holds the access token issued to the app.
type AppLoginTokenResponse struct {
	Token string `json:"token" doc:"personal access token"`
	Login string `json:"login" doc:"login of the signed-in user"`
}

type PostAppLoginTokenInput struct {
	Body AppLoginTokenRequest
}

type PostAppLoginTokenOutput struct {
	Body AppLoginTokenResponse
}

// PostAppLoginToken exchanges a one-time code and its verifier for a personal
// access token. A code is removed on its first use, whether it succeeds or not.
func PostAppLoginToken(ctx context.Context, input *PostAppLoginTokenInput) (*PostAppLoginTokenOutput, error) {
	c := ginCtx(ctx)
	_store := store.FromContext(c)

	ipKey := clientIPKey(c.ClientIP())
	if ok, wait := appLoginIPLimiter.Attempt(ipKey, time.Now()); !ok {
		log.Warn().Str("ip", ipKey).Msg("app sign-in rate limited")
		return nil, huma.ErrorWithHeaders(
			huma.Error429TooManyRequests("too_many_attempts"),
			http.Header{"Retry-After": []string{retryAfterSeconds(wait)}},
		)
	}

	entry, err := _store.AppLoginCodeConsume(appLoginCodeHash(input.Body.Code), appLoginNow().Unix())
	if errors.Is(err, types.RecordNotExist) {
		return nil, huma.Error400BadRequest(errAppLoginInvalidGrant)
	} else if err != nil {
		return nil, huma.Error500InternalServerError("Error redeeming app sign-in code", err)
	}
	if !appLoginVerifierPattern.MatchString(input.Body.CodeVerifier) ||
		subtle.ConstantTimeCompare([]byte(appLoginChallenge(input.Body.CodeVerifier)), []byte(entry.CodeChallenge)) != 1 {
		return nil, huma.Error400BadRequest(errAppLoginInvalidGrant)
	}

	user, err := _store.GetUser(entry.UserID)
	if err != nil {
		return nil, huma.Error400BadRequest(errAppLoginInvalidGrant)
	}

	accessToken := &model.AccessToken{
		UserID:    user.ID,
		Name:      appLoginTokenPrefix + entry.Device,
		TokenHash: newAccessTokenHash(),
		Scopes:    append([]string(nil), appLoginScopes...),
		CreatedAt: time.Now().Unix(),
	}
	if err := accessToken.Validate(user); err != nil {
		return nil, huma.Error500InternalServerError("Error creating access token", err)
	}
	signed, err := issueAccessToken(_store, user, accessToken)
	if err != nil {
		return nil, err
	}

	// A valid code was redeemed, so it does not count as a guess.
	appLoginIPLimiter.Forgive(ipKey)
	log.Info().Str("user", user.Login).Int64("token_id", accessToken.ID).Msg("mobile app signed in")
	return &PostAppLoginTokenOutput{Body: AppLoginTokenResponse{Token: signed, Login: user.Login}}, nil
}
