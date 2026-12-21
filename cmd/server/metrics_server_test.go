// Copyright 2026 crow Authors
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

package main

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

func newAgentContactGauges() (lastContact, lastWork *prometheus.GaugeVec) {
	lastContact = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "agent_last_contact_timestamp_seconds",
		Help:      "last contact",
	}, agentMetricLabels)
	lastWork = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "crow",
		Name:      "agent_last_work_timestamp_seconds",
		Help:      "last work",
	}, agentMetricLabels)
	return lastContact, lastWork
}

func TestSetAgentContactMetrics(t *testing.T) {
	tests := []struct {
		name            string
		agents          []*model.Agent
		wantLastContact string
		wantLastWork    string
	}{
		{
			name: "system and owned agents",
			agents: []*model.Agent{
				{ID: 1, Name: "zeus-1", OwnerID: model.IDNotSet, LastContact: 1796124147, LastWork: 1796116630},
				{ID: 2, Name: "my-runner", OwnerID: 7, LastContact: 1796124000, LastWork: 1796100000},
			},
			wantLastContact: `
# HELP crow_agent_last_contact_timestamp_seconds last contact
# TYPE crow_agent_last_contact_timestamp_seconds gauge
crow_agent_last_contact_timestamp_seconds{agent_id="1",name="zeus-1",system="true"} 1.796124147e+09
crow_agent_last_contact_timestamp_seconds{agent_id="2",name="my-runner",system="false"} 1.796124e+09
`,
			wantLastWork: `
# HELP crow_agent_last_work_timestamp_seconds last work
# TYPE crow_agent_last_work_timestamp_seconds gauge
crow_agent_last_work_timestamp_seconds{agent_id="1",name="zeus-1",system="true"} 1.79611663e+09
crow_agent_last_work_timestamp_seconds{agent_id="2",name="my-runner",system="false"} 1.7961e+09
`,
		},
		{
			name: "agents without contact or work are left out",
			agents: []*model.Agent{
				{ID: 3, Name: "registered-only", OwnerID: model.IDNotSet},
				{ID: 4, Name: "idle", OwnerID: model.IDNotSet, LastContact: 1796124147},
			},
			wantLastContact: `
# HELP crow_agent_last_contact_timestamp_seconds last contact
# TYPE crow_agent_last_contact_timestamp_seconds gauge
crow_agent_last_contact_timestamp_seconds{agent_id="4",name="idle",system="true"} 1.796124147e+09
`,
			wantLastWork: ``,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lastContact, lastWork := newAgentContactGauges()
			setAgentContactMetrics(lastContact, lastWork, tt.agents)

			require.NoError(t, testutil.CollectAndCompare(lastContact, strings.NewReader(tt.wantLastContact)))
			require.NoError(t, testutil.CollectAndCompare(lastWork, strings.NewReader(tt.wantLastWork)))
		})
	}
}

func TestSetAgentContactMetricsDropsDeletedAgents(t *testing.T) {
	lastContact, lastWork := newAgentContactGauges()

	setAgentContactMetrics(lastContact, lastWork, []*model.Agent{
		{ID: 1, Name: "kept", OwnerID: model.IDNotSet, LastContact: 100, LastWork: 90},
		{ID: 2, Name: "deleted", OwnerID: model.IDNotSet, LastContact: 100, LastWork: 90},
	})
	assert.Equal(t, 2, testutil.CollectAndCount(lastContact))
	assert.Equal(t, 2, testutil.CollectAndCount(lastWork))

	setAgentContactMetrics(lastContact, lastWork, []*model.Agent{
		{ID: 1, Name: "kept", OwnerID: model.IDNotSet, LastContact: 200, LastWork: 90},
	})
	assert.Equal(t, 1, testutil.CollectAndCount(lastContact))
	assert.Equal(t, 1, testutil.CollectAndCount(lastWork))
	assert.InDelta(t, 200, testutil.ToFloat64(lastContact.WithLabelValues("1", "kept", "true")), 0)
}
