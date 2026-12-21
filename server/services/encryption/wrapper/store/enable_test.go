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

package store

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

// aeadStandIn stands in for Tink: its ciphertext is base64 and only decrypts
// with the same key and associated data.
type aeadStandIn struct{ key string }

func (e aeadStandIn) Encrypt(plaintext, associatedData string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(e.key + "|" + associatedData + "|" + plaintext)), nil
}

func (e aeadStandIn) Decrypt(ciphertext, associatedData string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	prefix := e.key + "|" + associatedData + "|"
	if !strings.HasPrefix(string(raw), prefix) {
		return "", errors.New("decryption failed")
	}
	return strings.TrimPrefix(string(raw), prefix), nil
}

func (aeadStandIn) Disable() error { return nil }

func TestEncryptIfPlaintext(t *testing.T) {
	service := aeadStandIn{key: "k"}

	value := "plain"
	changed, err := encryptIfPlaintext(service, &value, "ad")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.NotEqual(t, "plain", value)

	encrypted := value
	changed, err = encryptIfPlaintext(service, &value, "ad")
	require.NoError(t, err)
	assert.False(t, changed, "a value that decrypts is encrypted already")
	assert.Equal(t, encrypted, value)

	empty := ""
	changed, err = encryptIfPlaintext(service, &empty, "ad")
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Empty(t, empty)
}

// Enabling encryption again, as the startup check does when it finds one
// plaintext value, encrypts that value and leaves the encrypted ones alone.
func TestEnableEncryptionTwiceOnDatabase(t *testing.T) {
	base, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, base.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = base.Close() })

	composite := NewCompositeStore(base, NewSecretStore(base), NewRegistryStore(base), NewUserStore(base), NewForgeStore(base), NewUserForgeStore(base))
	require.NoError(t, composite.SetEncryptionService(aeadStandIn{key: "k"}))

	push := []model.WebhookEvent{model.EventPush}
	secret := &model.Secret{RepoID: 1, Name: "encrypted", Value: "one", Events: push}
	require.NoError(t, composite.SecretCreate(secret))
	registry := &model.Registry{RepoID: 1, Address: "registry.example.com", Username: "u", Password: "pw"}
	require.NoError(t, composite.RegistryCreate(registry))
	user := &model.User{Login: "jane", ForgeID: 1, ForgeRemoteID: "1", AccessToken: "access", RefreshToken: "refresh", Hash: "h"}
	require.NoError(t, composite.CreateUser(user))
	forge := &model.Forge{Type: model.ForgeTypeForgejo, URL: "https://forge.example.com", Client: "c", ClientSecret: "client-secret"}
	require.NoError(t, composite.ForgeCreate(forge))
	userForge := &model.UserForge{UserID: user.ID, ForgeID: forge.ID, AccessToken: "uf-access", RefreshToken: "uf-refresh"}
	require.NoError(t, composite.UserForgeCreate(userForge))
	bucket := &model.BuildCacheBucket{OrgID: 1, Endpoint: "s3.example.com", Bucket: "b", SecretKey: "bucket-secret"}
	require.NoError(t, composite.BuildCacheBucketCreate(bucket))
	hook := &model.NotifyWebhook{RepoID: 1, URL: "https://hook.example.com", Secret: "hook-secret"}
	require.NoError(t, composite.NotifyWebhookCreate(hook))

	// A value left in plaintext, for example by an interrupted first run.
	require.NoError(t, base.SecretCreate(&model.Secret{RepoID: 1, Name: "plain", Value: "two", Events: push}))

	require.NoError(t, composite.EnableEncryption())
	require.NoError(t, composite.EnableEncryption())

	gotSecret, err := composite.SecretFind(&model.Repo{ID: 1}, "encrypted")
	require.NoError(t, err)
	assert.Equal(t, "one", gotSecret.Value)
	gotPlain, err := composite.SecretFind(&model.Repo{ID: 1}, "plain")
	require.NoError(t, err)
	assert.Equal(t, "two", gotPlain.Value)
	rawPlain, err := base.SecretFind(&model.Repo{ID: 1}, "plain")
	require.NoError(t, err)
	assert.NotEqual(t, "two", rawPlain.Value, "the plaintext secret is stored encrypted")

	gotRegistry, err := composite.RegistryFind(&model.Repo{ID: 1}, "registry.example.com")
	require.NoError(t, err)
	assert.Equal(t, "pw", gotRegistry.Password)

	gotUser, err := composite.GetUser(user.ID)
	require.NoError(t, err)
	assert.Equal(t, "access", gotUser.AccessToken)
	assert.Equal(t, "refresh", gotUser.RefreshToken)

	gotForge, err := composite.ForgeGet(forge.ID)
	require.NoError(t, err)
	assert.Equal(t, "client-secret", gotForge.ClientSecret)

	gotUserForge, err := composite.UserForgeGet(user.ID, forge.ID)
	require.NoError(t, err)
	assert.Equal(t, "uf-access", gotUserForge.AccessToken)
	assert.Equal(t, "uf-refresh", gotUserForge.RefreshToken)

	gotBucket, err := composite.BuildCacheBucketGet(bucket.ID)
	require.NoError(t, err)
	assert.Equal(t, "bucket-secret", gotBucket.SecretKey)

	gotHook, err := composite.NotifyWebhookGet(hook.ID)
	require.NoError(t, err)
	assert.Equal(t, "https://hook.example.com", gotHook.URL)
	assert.Equal(t, "hook-secret", gotHook.Secret)
}
