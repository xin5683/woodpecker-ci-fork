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

package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAddAppLoginCodes runs the migration twice on an existing database, as a
// server upgrade does, and checks that the hash is the primary key.
func TestAddAppLoginCodes(t *testing.T) {
	db, driver := testDB(t)
	_, _ = db.Exec("DROP TABLE IF EXISTS app_login_codes")

	for range 2 {
		tx, err := db.Begin()
		require.NoError(t, err)
		require.NoError(t, addAppLoginCodes(driver)(tx))
		require.NoError(t, tx.Commit())
	}

	insert := "INSERT INTO app_login_codes (code_hash, user_id, code_challenge, device, expires, created) VALUES (?, ?, ?, ?, ?, ?)"
	if driver == "postgres" {
		insert = "INSERT INTO app_login_codes (code_hash, user_id, code_challenge, device, expires, created) VALUES ($1, $2, $3, $4, $5, $6)"
	}
	_, err := db.Exec(insert, "hash", int64(1), "challenge", "iPhone", int64(4102444800), int64(4102444500))
	require.NoError(t, err)
	_, err = db.Exec(insert, "hash", int64(2), "challenge", "iPad", int64(4102444800), int64(4102444500))
	assert.Error(t, err, "a code hash is unique")
}
