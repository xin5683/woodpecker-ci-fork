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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

func TestIDTokenKeyEncryptionOnDatabase(t *testing.T) {
	base, err := datastore.NewEngine(&store.Opts{Driver: "sqlite3", Config: ":memory:"})
	require.NoError(t, err)
	require.NoError(t, base.Migrate(context.Background(), false))
	t.Cleanup(func() { _ = base.Close() })

	// A key stored before encryption was turned on.
	legacy := &model.IDTokenKey{KID: "legacy", Algorithm: "RS256", PrivateKey: "PEM-legacy", Created: 1, ActiveFrom: 1}
	require.NoError(t, base.IDTokenKeyCreate(legacy))

	composite := NewCompositeStore(base, NewSecretStore(base), NewRegistryStore(base), NewUserStore(base), NewForgeStore(base), NewUserForgeStore(base))
	first := keyedEncryption{key: "k1"}
	require.NoError(t, composite.SetEncryptionService(first))
	require.NoError(t, composite.EnableEncryption())

	raw := func() map[string]string {
		t.Helper()
		keys, err := base.IDTokenKeyList()
		require.NoError(t, err)
		out := map[string]string{}
		for _, k := range keys {
			out[k.KID] = k.PrivateKey
		}
		return out
	}
	read := func() map[string]string {
		t.Helper()
		keys, err := composite.IDTokenKeyList()
		require.NoError(t, err)
		out := map[string]string{}
		for _, k := range keys {
			out[k.KID] = k.PrivateKey
		}
		return out
	}

	assert.NotContains(t, raw()["legacy"], "PEM", "enabling encryption encrypts stored keys")
	assert.Equal(t, "PEM-legacy", read()["legacy"])

	created := &model.IDTokenKey{KID: "new", Algorithm: "RS256", PrivateKey: "PEM-new", Created: 2, ActiveFrom: 2}
	require.NoError(t, composite.IDTokenKeyCreate(created))
	assert.NotZero(t, created.ID)
	assert.Equal(t, "PEM-new", created.PrivateKey, "the caller's key stays in plaintext")
	assert.NotContains(t, raw()["new"], "PEM")
	assert.Equal(t, map[string]string{"legacy": "PEM-legacy", "new": "PEM-new"}, read())

	// A value copied to another key's row does not decrypt.
	_, err = first.Decrypt(raw()["new"], "id-token-key-legacy")
	require.Error(t, err)

	second := keyedEncryption{key: "k2"}
	require.NoError(t, composite.MigrateEncryption(second))
	_, err = first.Decrypt(raw()["new"], "id-token-key-new")
	require.Error(t, err, "migrated keys no longer decrypt with the old encryption")
	assert.Equal(t, map[string]string{"legacy": "PEM-legacy", "new": "PEM-new"}, read())

	require.NoError(t, composite.IDTokenKeyDelete(legacy.ID))
	assert.Equal(t, map[string]string{"new": "PEM-new"}, read())
}
