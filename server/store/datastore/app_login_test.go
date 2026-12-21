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
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func appLoginTestCode(hash string, userID, expires int64) *model.AppLoginCode {
	return &model.AppLoginCode{
		CodeHash:      hash,
		UserID:        userID,
		CodeChallenge: "challenge",
		Device:        "iPhone",
		Expires:       expires,
		Created:       expires - 300,
	}
}

func TestAppLoginCodes(t *testing.T) {
	store, closer := newTestStore(t, new(model.AppLoginCode))
	defer closer()

	require.NoError(t, store.AppLoginCodeCreate(appLoginTestCode("a", 1, 1000)))
	require.NoError(t, store.AppLoginCodeCreate(appLoginTestCode("b", 1, 1000)))
	require.NoError(t, store.AppLoginCodeCreate(appLoginTestCode("c", 2, 1000)))
	require.NoError(t, store.AppLoginCodeCreate(appLoginTestCode("old", 1, 500)))
	// A hash is unique.
	assert.Error(t, store.AppLoginCodeCreate(appLoginTestCode("a", 3, 1000)))

	// Expired codes are not counted.
	all, ofUser, err := store.AppLoginCodeCount(1, 600)
	require.NoError(t, err)
	assert.EqualValues(t, 3, all)
	assert.EqualValues(t, 2, ofUser)

	t.Run("consume returns the code once", func(t *testing.T) {
		code, err := store.AppLoginCodeConsume("a", 600)
		require.NoError(t, err)
		assert.Equal(t, int64(1), code.UserID)
		assert.Equal(t, "challenge", code.CodeChallenge)
		assert.Equal(t, "iPhone", code.Device)

		_, err = store.AppLoginCodeConsume("a", 600)
		assert.ErrorIs(t, err, types.RecordNotExist)
	})

	t.Run("unknown code", func(t *testing.T) {
		_, err := store.AppLoginCodeConsume("nope", 600)
		assert.ErrorIs(t, err, types.RecordNotExist)
	})

	t.Run("expired code is rejected and removed", func(t *testing.T) {
		// Expires at 1000, so it is expired at 1000.
		_, err := store.AppLoginCodeConsume("b", 1000)
		assert.ErrorIs(t, err, types.RecordNotExist)
		_, err = store.AppLoginCodeConsume("b", 0)
		assert.ErrorIs(t, err, types.RecordNotExist)
	})

	t.Run("delete expired", func(t *testing.T) {
		require.NoError(t, store.AppLoginCodeDeleteExpired(600))
		all, _, err := store.AppLoginCodeCount(1, 0)
		require.NoError(t, err)
		// Only "c" is left; "old" expired at 500.
		assert.EqualValues(t, 1, all)
		_, err = store.AppLoginCodeConsume("old", 0)
		assert.ErrorIs(t, err, types.RecordNotExist)
	})
}

func TestAppLoginCodeConsumeConcurrent(t *testing.T) {
	store, closer := newTestStore(t, new(model.AppLoginCode))
	defer closer()
	if store.driver == "sqlite3" {
		// Each connection to :memory: is its own database.
		store.db.SetMaxOpenConns(1)
	}

	const codes, callers = 10, 4
	for i := range codes {
		require.NoError(t, store.AppLoginCodeCreate(appLoginTestCode(fmt.Sprintf("code-%d", i), 1, 1000)))
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		wins = map[string]int{}
	)
	for i := range codes {
		hash := fmt.Sprintf("code-%d", i)
		for range callers {
			wg.Go(func() {
				code, err := store.AppLoginCodeConsume(hash, 600)
				if err != nil {
					assert.ErrorIs(t, err, types.RecordNotExist)
					return
				}
				mu.Lock()
				wins[code.CodeHash]++
				mu.Unlock()
			})
		}
	}
	wg.Wait()

	assert.Len(t, wins, codes)
	for hash, n := range wins {
		assert.Equal(t, 1, n, "code %s consumed %d times", hash, n)
	}
}
