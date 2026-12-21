// Copyright 2026 Woodpecker Authors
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
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/pipeline/rpc/proto"
)

func TestHostCapacityFromProto(t *testing.T) {
	assert.Nil(t, hostCapacityFromProto(nil), "agents predating host capacities send none")

	got := hostCapacityFromProto(&proto.HostCapacity{
		Group:             "box",
		Machine:           "m1",
		MachineName:       "artemis",
		Instance:          "self",
		Usage:             []*proto.HostUsage{{Instance: "other", Workflows: 1, Mem: 2, MilliCpus: 3}},
		BudgetMem:         16,
		BudgetMilliCpus:   8000,
		WorkflowMem:       4,
		WorkflowMilliCpus: 1000,
	})
	assert.Equal(t, &rpc.HostCapacity{
		Group:             "box",
		Machine:           "m1",
		MachineName:       "artemis",
		Instance:          "self",
		Usage:             []rpc.HostUsage{{Instance: "other", Workflows: 1, Mem: 2, MilliCPUs: 3}},
		BudgetMem:         16,
		BudgetMilliCPUs:   8000,
		WorkflowMem:       4,
		WorkflowMilliCPUs: 1000,
	}, got)
}
