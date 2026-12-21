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

package api

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func TestAgentCreationRetirementPolicy(t *testing.T) {
	for _, org := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			// The autoscaler pairs retirement with a one-workflow budget.
			budget := int64(0)
			if enabled {
				budget = 1
			}
			t.Run(fmt.Sprintf("org=%t/retire=%t", org, enabled), func(t *testing.T) {
				store := store_mocks.NewMockStore(t)
				store.On("AgentCreate", mock.MatchedBy(func(a *model.Agent) bool {
					return a.Name == "worker" && a.RetireOnExit == enabled && !a.Retired &&
						a.MaxLifetimeWorkflows == budget && a.WorkflowsClaimed == 0
				})).Return(nil).Once()
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body PostAgentBody
					require.NoError(t, json.UnmarshalRead(r.Body, &body))
					c := newAgentTestContext(t, r.Method, store)
					var out *PostAgentOutput
					var err error
					if org {
						assert.Equal(t, "/api/v1/orgs/5/agents", r.URL.Path)
						out, err = PostOrgAgent(testCtx(c), &PostOrgAgentInput{OrgID: 5, Body: body})
					} else {
						assert.Equal(t, "/api/v1/agents", r.URL.Path)
						out, err = PostAgent(testCtx(c), &PostAgentInput{Body: body})
					}
					require.NoError(t, err)
					require.NoError(t, json.MarshalWrite(w, out.Body))
				}))
				t.Cleanup(srv.Close)
				path := "/api/v1/agents"
				if org {
					path = "/api/v1/orgs/5/agents"
				}
				payload, err := json.Marshal(PostAgentBody{Name: "worker", RetireOnExit: enabled, MaxLifetimeWorkflows: budget})
				require.NoError(t, err)
				response, err := srv.Client().Post(srv.URL+path, "application/json", bytes.NewReader(payload))
				require.NoError(t, err)
				defer response.Body.Close()
				var got model.AgentWithToken
				require.NoError(t, json.UnmarshalRead(response.Body, &got))
				assert.Equal(t, enabled, got.RetireOnExit)
				assert.Equal(t, budget, got.MaxLifetimeWorkflows)
				assert.False(t, got.Retired)
			})
		}
	}
}
