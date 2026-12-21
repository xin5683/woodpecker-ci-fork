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
	"encoding/json"
	"fmt"
)

// addNotifyWebhooks creates the notify_webhooks table, which holds the
// notification webhooks of repositories and organizations.
func addNotifyWebhooks(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		id, big, indexes := "INTEGER PRIMARY KEY AUTOINCREMENT", "INTEGER", ""
		switch driver {
		case "postgres":
			id, big = "BIGSERIAL PRIMARY KEY", "BIGINT"
		case "mysql":
			id, big = "BIGINT PRIMARY KEY AUTO_INCREMENT", "BIGINT"
			indexes = `,
				INDEX idx_notify_webhooks_repo_id (repo_id),
				INDEX idx_notify_webhooks_org_id (org_id)`
		}
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS notify_webhooks (
				id %[1]s,
				org_id %[2]s NOT NULL DEFAULT 0,
				repo_id %[2]s NOT NULL DEFAULT 0,
				name VARCHAR(255) NOT NULL,
				url TEXT NOT NULL,
				host VARCHAR(255) NOT NULL,
				secret TEXT,
				format VARCHAR(20) NOT NULL,
				events TEXT,
				trigger_event VARCHAR(50) NOT NULL,
				target VARCHAR(255) NOT NULL,
				enabled BOOLEAN NOT NULL,
				last_delivery %[2]s NOT NULL DEFAULT 0,
				last_status INTEGER NOT NULL DEFAULT 0,
				last_error VARCHAR(500) NOT NULL,
				created %[2]s NOT NULL DEFAULT 0,
				updated %[2]s NOT NULL DEFAULT 0%[3]s
			)`, id, big, indexes)
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("create notify_webhooks: %w", err)
		}
		if driver != "mysql" {
			for _, index := range []string{
				"CREATE INDEX IF NOT EXISTS idx_notify_webhooks_repo_id ON notify_webhooks (repo_id)",
				"CREATE INDEX IF NOT EXISTS idx_notify_webhooks_org_id ON notify_webhooks (org_id)",
			} {
				if _, err := tx.Exec(index); err != nil {
					return fmt.Errorf("create notify_webhooks index: %w", err)
				}
			}
		}
		return nil
	}
}

// notifyWebhookTriggerEvents replaces the single trigger_event of notification
// webhooks with a trigger_events list and adds last_sent, which keeps a pull
// request outcome from being sent twice. Fresh databases get both columns from
// the baseline and skip it.
func notifyWebhookTriggerEvents(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		if !tableExists(tx, "notify_webhooks") {
			return nil
		}
		if err := addColumnIfNotExists("notify_webhooks", "last_sent", "VARCHAR(64) NOT NULL DEFAULT ''")(tx); err != nil {
			return err
		}
		if !columnExists(tx, "notify_webhooks", "trigger_event") {
			return nil
		}
		if err := addColumnIfNotExists("notify_webhooks", "trigger_events", "TEXT")(tx); err != nil {
			return err
		}

		rows, err := tx.Query("SELECT id, trigger_event FROM notify_webhooks WHERE trigger_event <> ''")
		if err != nil {
			return fmt.Errorf("read notify_webhooks triggers: %w", err)
		}
		defer rows.Close()
		type hookRow struct {
			id      int64
			trigger string
		}
		var pending []hookRow
		for rows.Next() {
			var r hookRow
			if err := rows.Scan(&r.id, &r.trigger); err != nil {
				return fmt.Errorf("scan notify_webhooks row: %w", err)
			}
			pending = append(pending, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()

		// Postgres uses $N placeholders; SQLite and MySQL use ?.
		updateStmt := "UPDATE notify_webhooks SET trigger_events = ? WHERE id = ?"
		if driver == "postgres" {
			updateStmt = "UPDATE notify_webhooks SET trigger_events = $1 WHERE id = $2"
		}
		for _, r := range pending {
			list, err := json.Marshal([]string{r.trigger})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(updateStmt, string(list), r.id); err != nil {
				return fmt.Errorf("backfill notify_webhooks %d trigger_events: %w", r.id, err)
			}
		}

		if _, err := tx.Exec("ALTER TABLE notify_webhooks DROP COLUMN trigger_event"); err != nil {
			return fmt.Errorf("drop notify_webhooks.trigger_event: %w", err)
		}
		return nil
	}
}
