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

package grpc

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/pipeline/rpc/proto"
	"codefloe.com/crowci/crow/v7/server/model"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	"codefloe.com/crowci/crow/v7/server/store/datastore"
)

func TestRetirementPolicyPreservesReusableTokens(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("retire=%t", enabled), func(t *testing.T) {
			db, err := datastore.NewEngine(&store.Opts{Driver: datastore.DriverSqlite, Config: filepath.Join(t.TempDir(), "agents.sqlite")})
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, db.Close()) })
			require.NoError(t, db.Migrate(t.Context(), true))
			agent := &model.Agent{Name: "worker", OwnerID: 1, Token: "reusable-token", RetireOnExit: enabled}
			require.NoError(t, db.AgentCreate(agent))
			q := queue_mocks.NewMockQueue(t)
			if enabled {
				q.On("KickAgentWorkers", agent.ID).Once()
			}
			peer := RPC{store: db, queue: q, metrics: newTestGRPCMetrics()}
			auth := NewCrowAuthServer(NewJWTManager("fixture-secret"), "", db)
			ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("agent_id", fmt.Sprint(agent.ID)))
			info := rpc.AgentInfo{ProtocolVersion: proto.Version, Backend: "dummy"}
			_, _, err = peer.RegisterAgent(ctx, info)
			require.NoError(t, err)
			require.NoError(t, peer.RetireAgent(ctx))
			res, err := auth.Auth(t.Context(), &proto.AuthRequest{AgentToken: agent.Token, AgentId: -1})
			require.NoError(t, err)
			assert.Equal(t, agent.ID, res.AgentId)
			_, _, err = peer.RegisterAgent(ctx, info)
			if enabled {
				assert.Equal(t, codes.FailedPrecondition, status.Code(err))
			} else {
				require.NoError(t, err)
				require.NoError(t, peer.RetireAgent(ctx))
				_, _, err = peer.RegisterAgent(ctx, info)
				require.NoError(t, err)
			}
			got, err := db.AgentFind(agent.ID)
			require.NoError(t, err)
			assert.Equal(t, enabled, got.Retired)
		})
	}
}
