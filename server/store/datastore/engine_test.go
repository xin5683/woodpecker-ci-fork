// Copyright 2021 Woodpecker Authors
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
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
)

func testDriverConfig() (driver, config string) {
	driver = DriverSqlite
	config = ":memory:"

	switch {
	case os.Getenv("CROW_DATABASE_DRIVER") != "":
		driver = os.Getenv("CROW_DATABASE_DRIVER")
		config = os.Getenv("CROW_DATABASE_DATASOURCE")
	case os.Getenv("WOODPECKER_DATABASE_DRIVER") != "":
		driver = os.Getenv("WOODPECKER_DATABASE_DRIVER")
		config = os.Getenv("WOODPECKER_DATABASE_DATASOURCE")
	}
	if driver == DriverSqlite && config == "" {
		config = ":memory:"
	}
	return driver, config
}

// newTestStore creates a new database connection for testing purposes.
// The database driver and connection string are provided by
// environment variables, with fallback to in-memory sqlite.
func newTestStore(t *testing.T, tables ...any) (*storage, func()) {
	t.Helper()
	driver, dsn := testDriverConfig()

	sqldb, err := sql.Open(driver, dsn)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	if driver == DriverSqlite {
		sqldb.SetMaxOpenConns(1)
	}

	db := newBunDB(sqldb, driver)

	ctx := context.Background()
	if driver != DriverSqlite {
		for i := len(tables) - 1; i >= 0; i-- {
			_, _ = db.NewDropTable().Model(tables[i]).IfExists().Cascade().Exec(ctx)
		}
	}
	for _, table := range tables {
		_, err := db.NewCreateTable().Model(table).IfNotExists().Exec(ctx)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
	}

	cleanup := func() {
		ctx := context.Background()
		for i := len(tables) - 1; i >= 0; i-- {
			_, _ = db.NewDropTable().Model(tables[i]).IfExists().Cascade().Exec(ctx)
		}
		if err := db.Close(); err != nil {
			t.Error(err)
			t.FailNow()
		}
	}

	return &storage{
		db:     db,
		driver: driver,
	}, cleanup
}
