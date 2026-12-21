// Copyright 2023 Woodpecker Authors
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

package rpc

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/pipeline/rpc/proto"
)

func TestWaitRetriesUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result error
	}{
		{"completion", nil},
		{"cancellation", status.Error(codes.Unknown, "queue: task canceled")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer := &waitRetryClient{result: tc.result}
			c := &client{client: peer}
			err := c.Wait(t.Context(), "42")
			assert.ErrorIs(t, err, tc.result)
			assert.Equal(t, 2, peer.calls)
		})
	}
}

type waitRetryClient struct {
	proto.CrowClient
	calls  int
	result error
}

func (c *waitRetryClient) Wait(_ context.Context, _ *proto.WaitRequest, _ ...grpc.CallOption) (*proto.Empty, error) {
	c.calls++
	if c.calls == 1 {
		return nil, status.Error(codes.Unavailable, "too many connections")
	}
	return &proto.Empty{}, c.result
}

// TestProcessLogsFlushesUnderSteadyOutput guards against the flush timer being
// restarted by every incoming entry, which starved it under steady log output.
func TestProcessLogsFlushesUnderSteadyOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		peer := &logRecordingClient{}
		c := &client{
			client:      peer,
			logs:        make(chan *proto.LogEntry),
			logsDrained: make(chan struct{}),
		}
		go c.processLogs(t.Context())

		// Emit an entry every half period for three periods.
		for range 6 {
			c.logs <- &proto.LogEntry{Data: []byte("line")}
			time.Sleep(maxLogFlushPeriod / 2)
		}
		synctest.Wait()

		assert.GreaterOrEqual(t, peer.calls, 2)

		close(c.logs)
		<-c.logsDrained
	})
}

type logRecordingClient struct {
	proto.CrowClient
	calls int
}

func (c *logRecordingClient) Log(_ context.Context, _ *proto.LogRequest, _ ...grpc.CallOption) (*proto.Empty, error) {
	c.calls++
	return &proto.Empty{}, nil
}

func TestHostCapacityToProto(t *testing.T) {
	assert.Nil(t, hostCapacityToProto(nil), "a nil capacity leaves the server's as it is")

	got := hostCapacityToProto(&rpc.HostCapacity{
		Group:             "box",
		Machine:           "m1",
		MachineName:       "artemis",
		Instance:          "self",
		Usage:             []rpc.HostUsage{{Instance: "other", Workflows: 1, Mem: 2, MilliCPUs: 3}},
		BudgetMem:         16,
		BudgetMilliCPUs:   8000,
		WorkflowMem:       4,
		WorkflowMilliCPUs: 1000,
	})
	assert.Equal(t, "artemis", got.GetMachineName())
	assert.Equal(t, "m1", got.GetMachine())
	assert.Equal(t, int64(1000), got.GetWorkflowMilliCpus())
	assert.Equal(t, "other", got.GetUsage()[0].GetInstance())
}

func TestRetireAgentFlushesLogsBeforeReporting(t *testing.T) {
	for _, tc := range []struct {
		name              string
		logErr, retireErr error
		events            []string
	}{
		{name: "retired", events: []string{"log", "retire"}},
		{name: "legacy server", retireErr: status.Error(codes.Unimplemented, "old server"), events: []string{"log", "retire", "unregister"}},
		{name: "lost notification", retireErr: status.Error(codes.Unavailable, "offline"), events: []string{"log", "retire"}},
		{name: "failed log delivery", logErr: errors.New("log rejected"), events: []string{"log", "retire"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer := &retirementRecordingClient{logErr: tc.logErr, retireErr: tc.retireErr}
			c := &client{client: peer, logs: make(chan *proto.LogEntry, 1), logsDrained: make(chan struct{})}
			c.logs <- &proto.LogEntry{Data: []byte("last line")}
			go c.processLogs(t.Context())
			err := c.RetireAgent(t.Context())
			switch {
			case status.Code(tc.retireErr) != codes.Unimplemented:
				assert.ErrorIs(t, err, tc.retireErr)
			default:
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.events, peer.events)
		})
	}
}

type retirementRecordingClient struct {
	proto.CrowClient
	logErr, retireErr error
	events            []string
	logDelay          time.Duration
	rpcBudget         time.Duration
}

func (c *retirementRecordingClient) Log(context.Context, *proto.LogRequest, ...grpc.CallOption) (*proto.Empty, error) {
	c.events = append(c.events, "log")
	time.Sleep(c.logDelay)
	err := c.logErr
	c.logErr = nil
	return &proto.Empty{}, err
}

func (c *retirementRecordingClient) RetireAgent(ctx context.Context, _ *proto.Empty, _ ...grpc.CallOption) (*proto.Empty, error) {
	c.events = append(c.events, "retire")
	if deadline, ok := ctx.Deadline(); ok {
		c.rpcBudget = time.Until(deadline)
	}
	return &proto.Empty{}, c.retireErr
}

func (c *retirementRecordingClient) UnregisterAgent(context.Context, *proto.Empty, ...grpc.CallOption) (*proto.Empty, error) {
	c.events = append(c.events, "unregister")
	return &proto.Empty{}, nil
}

func TestRetireAgentAfterEarlierLogFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		peer := &retirementRecordingClient{logErr: errors.New("earlier batch rejected")}
		c := &client{client: peer, logs: make(chan *proto.LogEntry), logsDrained: make(chan struct{})}
		go c.processLogs(t.Context())
		c.logs <- &proto.LogEntry{Data: []byte("earlier line")}
		time.Sleep(maxLogFlushPeriod)
		synctest.Wait()
		c.logs <- &proto.LogEntry{Data: []byte("last line")}
		assert.NoError(t, c.RetireAgent(t.Context()))
		assert.Equal(t, []string{"log", "log", "retire"}, peer.events)
	})
}

func TestRetireAgentDrainBudget(t *testing.T) {
	for _, delay := range []time.Duration{time.Second, 3 * time.Second} {
		t.Run(delay.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				peer := &retirementRecordingClient{logDelay: delay}
				c := &client{client: peer, logs: make(chan *proto.LogEntry, 1), logsDrained: make(chan struct{})}
				c.logs <- &proto.LogEntry{Data: []byte("last line")}
				go c.processLogs(t.Context())
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				err := c.RetireAgent(ctx)
				<-c.logsDrained
				if delay > logDrainCloseTimeout {
					assert.ErrorIs(t, err, context.DeadlineExceeded)
					assert.Equal(t, []string{"log"}, peer.events)
				} else {
					assert.NoError(t, err)
					assert.Equal(t, []string{"log", "retire"}, peer.events)
					assert.Equal(t, 3*time.Second, peer.rpcBudget)
				}
			})
		})
	}
}

func TestExtendReportsLostWorkflow(t *testing.T) {
	c := &client{client: extendClient{err: status.Error(codes.FailedPrecondition, "workflow is not assigned to this agent")}}
	assert.ErrorIs(t, c.Extend(t.Context(), "42"), rpc.ErrNotAssigned)

	c = &client{client: extendClient{err: status.Error(codes.PermissionDenied, "denied")}}
	err := c.Extend(t.Context(), "42")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, rpc.ErrNotAssigned)
}

type extendClient struct {
	proto.CrowClient
	err error
}

func (c extendClient) Extend(_ context.Context, _ *proto.ExtendRequest, _ ...grpc.CallOption) (*proto.Empty, error) {
	return nil, c.err
}
