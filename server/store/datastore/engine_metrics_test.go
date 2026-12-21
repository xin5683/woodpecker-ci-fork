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
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterDBStats(t *testing.T) {
	reg := prometheus.NewRegistry()
	db := sql.OpenDB(unusedConnector{})
	t.Cleanup(func() { _ = db.Close() })

	registerDBStats(reg, db)
	// A second engine in the same process must not panic or replace the first.
	registerDBStats(reg, db)

	families, err := reg.Gather()
	require.NoError(t, err)

	names := make(map[string]bool, len(families))
	for _, f := range families {
		names[f.GetName()] = true
	}
	assert.True(t, names["go_sql_wait_count_total"])
	assert.True(t, names["go_sql_wait_duration_seconds_total"])
	assert.True(t, names["go_sql_max_open_connections"])
}

// unusedConnector satisfies driver.Connector for a pool that never connects.
type unusedConnector struct{}

func (unusedConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New("not connected")
}

func (unusedConnector) Driver() driver.Driver { return nil }
