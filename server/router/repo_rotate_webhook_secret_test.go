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
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/shared/token"
)

// The hookToken helper signs a webhook access token for the repository the way
// activation does.
func hookToken(t *testing.T, repo *model.Repo, secret string) string {
	t.Helper()
	tok := token.New(token.HookToken)
	tok.Set("repo-forge-remote-id", string(repo.ForgeRemoteID))
	tok.Set("forge-id", strconv.FormatInt(repo.ForgeID, 10))
	signed, err := tok.Sign(secret)
	require.NoError(t, err)
	return signed
}

func parseHookToken(raw, secret string) error {
	_, err := token.Parse([]token.Type{token.HookToken}, raw, func(*token.Token) (string, error) {
		return secret, nil
	})
	return err
}

// Rotating the webhook secret revokes a leaked webhook URL, see #1830.
func TestRotateRepoWebhookSecret(t *testing.T) {
	t.Run("revokes the old webhook URL and registers a new one", func(t *testing.T) {
		f := newAdminNoPermFixture(t, adminNoPermForgeID)
		oldHash := f.repo.Hash
		leaked := hookToken(t, f.repo, oldHash)

		var hookURL string
		var activatedHash string
		f.forge.On("Deactivate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
		f.forge.On("Activate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) {
				if repo, ok := args.Get(2).(*model.Repo); ok {
					activatedHash = repo.Hash
				}
				hookURL = args.String(3)
			}).Return(nil).Once()

		w := f.post(repoPath(f.repo, "/rotate-webhook-secret"))
		require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

		stored, err := f.store.GetRepo(f.repo.ID)
		require.NoError(t, err)
		assert.NotEqual(t, oldHash, stored.Hash)
		assert.NotEmpty(t, stored.Hash)
		// The forge gets the new hash as the webhook secret.
		assert.Equal(t, stored.Hash, activatedHash)

		u, err := url.Parse(hookURL)
		require.NoError(t, err)
		issued := u.Query().Get("access_token")
		require.NotEmpty(t, issued)
		assert.NoError(t, parseHookToken(issued, stored.Hash), "the new webhook URL must be accepted")
		assert.Error(t, parseHookToken(leaked, stored.Hash), "the leaked webhook URL must be rejected")
	})

	t.Run("keeps the new secret when the forge refuses the webhook", func(t *testing.T) {
		f := newAdminNoPermFixture(t, adminNoPermForgeID)
		oldHash := f.repo.Hash
		f.forge.On("Deactivate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
		f.forge.On("Activate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(errors.New("forge down")).Once()

		w := f.post(repoPath(f.repo, "/rotate-webhook-secret"))
		assert.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())

		// The leaked secret stays revoked, a repair registers the webhook later.
		stored, err := f.store.GetRepo(f.repo.ID)
		require.NoError(t, err)
		assert.NotEqual(t, oldHash, stored.Hash)
	})
}
