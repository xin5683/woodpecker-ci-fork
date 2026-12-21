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

// addArtifacts creates the artifacts table and adds the artifact limits and
// usage counters to the build cache management tables. On MySQL name is
// VARBINARY: every text collation ignores case or trailing spaces, which would
// merge distinct artifact names.
func addArtifacts(driver string) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		id, big, name, indexes := "INTEGER PRIMARY KEY AUTOINCREMENT", "INTEGER", "VARCHAR(128)", ""
		switch driver {
		case "postgres":
			id, big = "BIGSERIAL PRIMARY KEY", "BIGINT"
		case "mysql":
			id, big, name = "BIGINT PRIMARY KEY AUTO_INCREMENT", "BIGINT", "VARBINARY(128)"
			indexes = `,
				INDEX idx_artifacts_repo_id (repo_id, id),
				INDEX idx_artifacts_pipeline_id (pipeline_id),
				INDEX idx_artifacts_stale (committed, expires, created)`
		}
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS artifacts (
				id %[1]s,
				repo_id %[2]s NOT NULL,
				pipeline_id %[2]s NOT NULL,
				workflow_id %[2]s NOT NULL,
				name %[3]s NOT NULL,
				size %[2]s NOT NULL DEFAULT 0,
				sha256 VARCHAR(64) NOT NULL DEFAULT '',
				committed BOOLEAN NOT NULL DEFAULT false,
				created %[2]s NOT NULL DEFAULT 0,
				expires %[2]s NOT NULL DEFAULT 0,
				UNIQUE(workflow_id, name)%[4]s
			)`, id, big, name, indexes)
		if _, err := tx.Exec(ddl); err != nil {
			return fmt.Errorf("create artifacts: %w", err)
		}
		if driver != "mysql" {
			for _, index := range []string{
				"CREATE INDEX IF NOT EXISTS idx_artifacts_repo_id ON artifacts (repo_id, id)",
				"CREATE INDEX IF NOT EXISTS idx_artifacts_pipeline_id ON artifacts (pipeline_id)",
				"CREATE INDEX IF NOT EXISTS idx_artifacts_stale ON artifacts (committed, expires, created)",
			} {
				if _, err := tx.Exec(index); err != nil {
					return fmt.Errorf("create artifact index: %w", err)
				}
			}
		}

		columns := map[string][]string{
			"build_cache_settings": {"artifact_max_size", "artifact_max_egress", "artifact_retention_days"},
			"build_cache_usage":    {"artifact_uploads", "artifact_downloads", "artifact_egress", "artifact_ingress"},
		}
		for table, names := range columns {
			for _, column := range names {
				if err := addColumnIfNotExists(table, column, "BIGINT NOT NULL DEFAULT 0")(tx); err != nil {
					return fmt.Errorf("add %s.%s: %w", table, column, err)
				}
			}
		}
		if err := addColumnIfNotExists("build_cache_settings", "artifacts_disabled", "BOOLEAN NOT NULL DEFAULT false")(tx); err != nil {
			return fmt.Errorf("add build_cache_settings.artifacts_disabled: %w", err)
		}
		return nil
	}
}
