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

// addPushDevices creates the push_devices table, which holds the mobile
// devices that receive push notifications through the push relay.
func addPushDevices(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		id, big, indexes := "INTEGER PRIMARY KEY AUTOINCREMENT", "INTEGER", ""
		switch driver {
		case "postgres":
			id, big = "BIGSERIAL PRIMARY KEY", "BIGINT"
		case "mysql":
			id, big = "BIGINT PRIMARY KEY AUTO_INCREMENT", "BIGINT"
			indexes = `,
				INDEX idx_push_devices_user_id (user_id)`
		}
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS push_devices (
				id %[1]s,
				user_id %[2]s NOT NULL,
				token VARCHAR(255) NOT NULL UNIQUE,
				platform VARCHAR(20) NOT NULL,
				name VARCHAR(255) NOT NULL,
				created %[2]s NOT NULL DEFAULT 0,
				updated %[2]s NOT NULL DEFAULT 0%[3]s
			)`, id, big, indexes)
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("create push_devices: %w", err)
		}
		if driver != "mysql" {
			if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS idx_push_devices_user_id ON push_devices (user_id)"); err != nil {
				return fmt.Errorf("create push_devices index: %w", err)
			}
		}
		return nil
	}
}
