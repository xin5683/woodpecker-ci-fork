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

package datastore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestIDTokenKeys(t *testing.T) {
	store, closer := newTestStore(t, new(model.IDTokenKey))
	defer closer()

	later := &model.IDTokenKey{KID: "later", Algorithm: "RS256", PrivateKey: "b", Created: 1, ActiveFrom: 200}
	earlier := &model.IDTokenKey{KID: "earlier", Algorithm: "RS256", PrivateKey: "a", Created: 1, ActiveFrom: 100}
	require.NoError(t, store.IDTokenKeyCreate(later))
	require.NoError(t, store.IDTokenKeyCreate(earlier))
	assert.NotZero(t, later.ID)

	keys, err := store.IDTokenKeyList()
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Equal(t, "earlier", keys[0].KID, "ordered by activation")
	assert.Equal(t, "later", keys[1].KID)

	earlier.PrivateKey = "encrypted"
	require.NoError(t, store.IDTokenKeyUpdate(earlier))
	require.NoError(t, store.IDTokenKeyDelete(later.ID))

	keys, err = store.IDTokenKeyList()
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "encrypted", keys[0].PrivateKey)
	assert.Equal(t, int64(100), keys[0].ActiveFrom)
}
