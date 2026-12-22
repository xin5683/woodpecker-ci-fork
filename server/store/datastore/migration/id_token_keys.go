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
	"database/sql"
	"fmt"
)

// addIDTokenKeys creates the id_token_keys table, which holds the keys that
// sign the OIDC ID tokens of pipeline steps.
func addIDTokenKeys(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		id, big := "INTEGER PRIMARY KEY AUTOINCREMENT", "INTEGER"
		switch driver {
		case "postgres":
			id, big = "BIGSERIAL PRIMARY KEY", "BIGINT"
		case "mysql":
			id, big = "BIGINT PRIMARY KEY AUTO_INCREMENT", "BIGINT"
		}
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS id_token_keys (
				id %[1]s,
				kid VARCHAR(64) NOT NULL UNIQUE,
				algorithm VARCHAR(16) NOT NULL,
				private_key TEXT NOT NULL,
				created %[2]s NOT NULL DEFAULT 0,
				active_from %[2]s NOT NULL DEFAULT 0
			)`, id, big)
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("create id_token_keys: %w", err)
		}
		return nil
	}
}
