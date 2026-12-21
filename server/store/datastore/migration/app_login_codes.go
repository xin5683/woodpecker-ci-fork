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

// addAppLoginCodes creates app_login_codes, which holds the pending one-time
// codes the mobile app exchanges for an access token. Codes are keyed by
// their SHA-256, so the raw code is never stored.
func addAppLoginCodes(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		big, indexes := "INTEGER", ""
		switch driver {
		case "postgres":
			big = "BIGINT"
		case "mysql":
			big = "BIGINT"
			indexes = `,
				INDEX idx_app_login_codes_user_id (user_id)`
		}
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS app_login_codes (
				code_hash VARCHAR(64) PRIMARY KEY,
				user_id %[1]s NOT NULL,
				code_challenge VARCHAR(64) NOT NULL,
				device VARCHAR(255) NOT NULL,
				expires %[1]s NOT NULL,
				created %[1]s NOT NULL%[2]s
			)`, big, indexes)
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("create app_login_codes: %w", err)
		}
		if driver != "mysql" {
			if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS idx_app_login_codes_user_id ON app_login_codes (user_id)"); err != nil {
				return fmt.Errorf("create app_login_codes index: %w", err)
			}
		}
		return nil
	}
}
