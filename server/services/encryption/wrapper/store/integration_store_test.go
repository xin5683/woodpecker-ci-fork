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

// keyedEncryption stands in for Tink: its ciphertext is base64 and only
// decrypts with the same key and associated data.
type keyedEncryption struct{ key string }

func (e keyedEncryption) Encrypt(plaintext, associatedData string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(e.key + "|" + associatedData + "|" + plaintext)), nil
}

func (e keyedEncryption) Decrypt(ciphertext, associatedData string) (string, error) {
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

func (keyedEncryption) Disable() error { return nil }

func TestIntegrationEncryptionOnDatabase(t *testing.T) {
	base, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, base.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = base.Close() })

	// A config written before integrations were encrypted.
	legacy := &model.Integration{UserID: 1, Name: "legacy", Type: model.IntegrationTypeVault, Config: `{"token":"a"}`, IsActive: true}
	require.NoError(t, base.IntegrationCreate(legacy))

	composite := NewCompositeStore(base, NewSecretStore(base), NewRegistryStore(base), NewUserStore(base), NewForgeStore(base), NewUserForgeStore(base))
	first := keyedEncryption{key: "k1"}
	require.NoError(t, composite.SetEncryptionService(first))

	raw := func(id int64) *model.Integration {
		t.Helper()
		integration, err := base.IntegrationFind(id)
		require.NoError(t, err)
		return integration
	}
	read := func(id int64) *model.Integration {
		t.Helper()
		integration, err := composite.IntegrationFind(id)
		require.NoError(t, err)
		return integration
	}

	assert.JSONEq(t, `{"token":"a"}`, read(legacy.ID).Config, "a plaintext config is read as it is")

	require.NoError(t, composite.EncryptPlaintextIntegrations())
	assert.NotContains(t, raw(legacy.ID).Config, "token")
	assert.JSONEq(t, `{"token":"a"}`, read(legacy.ID).Config)

	created := &model.Integration{UserID: 1, Name: "new", Type: model.IntegrationTypeVault, Config: `{"token":"b"}`, IsActive: true}
	require.NoError(t, composite.IntegrationCreate(created))
	assert.Equal(t, "new", raw(created.ID).Name)
	assert.True(t, raw(created.ID).IsActive)
	assert.NotContains(t, raw(created.ID).Config, "token")
	assert.JSONEq(t, `{"token":"b"}`, read(created.ID).Config)

	// Enabling encryption again does not encrypt twice.
	require.NoError(t, composite.EnableEncryption())
	assert.JSONEq(t, `{"token":"b"}`, read(created.ID).Config)

	// The config-only write keeps a change made to another field in between.
	changed := read(created.ID)
	changed.Description = "kept"
	require.NoError(t, composite.IntegrationUpdate(changed))
	require.NoError(t, composite.IntegrationUpdateConfig(created.ID, `{"token":"c"}`))
	assert.Equal(t, "kept", read(created.ID).Description)
	assert.JSONEq(t, `{"token":"c"}`, read(created.ID).Config)

	// A ciphertext copied to another row does not decrypt there. The row is
	// marked, lists keep working, and it can be deleted.
	require.NoError(t, base.IntegrationUpdateConfig(legacy.ID, raw(created.ID).Config))
	broken := read(legacy.ID)
	assert.True(t, broken.ConfigUnreadable)
	assert.Empty(t, broken.Config)
	list, err := composite.IntegrationListAll(nil)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	// Rotation re-encrypts the readable config and leaves the broken one alone.
	brokenCipher := raw(legacy.ID).Config
	second := keyedEncryption{key: "k2"}
	require.NoError(t, composite.MigrateEncryption(second))
	assert.Equal(t, brokenCipher, raw(legacy.ID).Config)
	assert.JSONEq(t, `{"token":"c"}`, read(created.ID).Config)

	require.NoError(t, composite.IntegrationDelete(broken))
	_, err = base.IntegrationFind(legacy.ID)
	require.Error(t, err)
}
