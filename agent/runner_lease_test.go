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

package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	agentrpc "codefloe.com/crowci/crow/v7/agent/rpc"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	rpcmocks "codefloe.com/crowci/crow/v7/pipeline/rpc/mocks"
	"codefloe.com/crowci/crow/v7/shared/constant"
)

// shortLease makes the lease renew every 5ms and expire after 50ms for the
// duration of the test.
func shortLease(t *testing.T) {
	t.Helper()
	interval, cutoff := leaseRenewInterval, leaseCutoff
	leaseRenewInterval, leaseCutoff = 5*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { leaseRenewInterval, leaseCutoff = interval, cutoff })
}

// runKeepLease runs keepLease until it gives the lease up or timeout passes,
// and returns the cause it gave the lease up with, or nil.
func runKeepLease(t *testing.T, client rpc.Peer, timeout time.Duration) error {
	t.Helper()
	runner := &Runner{client: client}
	owned, lose := context.WithCancelCause(context.Background())
	defer lose(nil)
	ctx, stop := context.WithTimeout(owned, timeout)
	defer stop()

	done := make(chan struct{})
	go func() {
		runner.keepLease(ctx, "1", zerolog.Nop(), lose)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout + time.Second):
		t.Fatal("keepLease did not return")
	}
	return (&workflowLease{ctx: owned}).lost()
}

func TestLeaseCutoffStaysBelowServerLeaseTimeout(t *testing.T) {
	assert.Less(t, leaseCutoff, constant.LeaseTimeout)
	assert.Less(t, leaseRenewInterval, leaseCutoff)
}

func TestKeepLeaseRenews(t *testing.T) {
	shortLease(t)
	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Extend(mock.Anything, "1").Return(nil)

	assert.NoError(t, runKeepLease(t, client, 200*time.Millisecond))
}

func TestKeepLeaseGivesUpWhenNotAssigned(t *testing.T) {
	shortLease(t)
	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Extend(mock.Anything, "1").Return(fmt.Errorf("%w: reassigned", rpc.ErrNotAssigned)).Once()

	start := time.Now()
	err := runKeepLease(t, client, time.Second)
	require.ErrorIs(t, err, errLeaseLost)
	assert.ErrorIs(t, err, rpc.ErrNotAssigned)
	assert.Less(t, time.Since(start), leaseCutoff, "the agent must not wait for the cutoff once the server took the workflow")
}

func TestKeepLeaseGivesUpAfterFailedRenewals(t *testing.T) {
	shortLease(t)
	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Extend(mock.Anything, "1").Return(errors.New("server unreachable"))

	start := time.Now()
	err := runKeepLease(t, client, time.Second)
	require.ErrorIs(t, err, errLeaseLost)
	assert.GreaterOrEqual(t, time.Since(start), leaseCutoff)
}

// The client retries an unreachable server until its context ends, so a
// renewal can block far longer than the cutoff.
func TestKeepLeaseGivesUpWhenRenewalHangs(t *testing.T) {
	shortLease(t)
	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Extend(mock.Anything, "1").RunAndReturn(func(ctx context.Context, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	})

	require.ErrorIs(t, runKeepLease(t, client, time.Second), errLeaseLost)
}

func TestKeepLeaseKeepsWorkflowOnAgentShutdown(t *testing.T) {
	shortLease(t)
	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Extend(mock.Anything, "1").Return(agentrpc.ErrAgentShuttingDown).Once()

	assert.NoError(t, runKeepLease(t, client, time.Second),
		"a stopping agent preserves its workflows for adoption, so it must not cancel them")
}

// blockingBackend runs every step until its context ends and records whether
// the workflow was torn down.
type blockingBackend struct {
	destroyed chan struct{}
}

func (b *blockingBackend) Name() string                     { return "blocking" }
func (b *blockingBackend) IsAvailable(context.Context) bool { return true }
func (b *blockingBackend) Flags() []cli.Flag                { return nil }

func (b *blockingBackend) Load(context.Context) (*backend.BackendInfo, error) {
	return &backend.BackendInfo{}, nil
}

func (b *blockingBackend) SetupWorkflow(context.Context, *backend.Config, string) error {
	return nil
}
func (b *blockingBackend) StartStep(context.Context, *backend.Step, string) error { return nil }

func (b *blockingBackend) WaitStep(ctx context.Context, _ *backend.Step, _ string) (*backend.State, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (b *blockingBackend) TailStep(context.Context, *backend.Step, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func (b *blockingBackend) DestroyStep(context.Context, *backend.Step, string) error { return nil }

func (b *blockingBackend) DestroyWorkflow(context.Context, *backend.Config, string) error {
	close(b.destroyed)
	return nil
}

// TestRunCancelsWorkflowWithLostLease guards against a workflow running on
// two agents: once the server took the workflow away, the agent tears it down
// and does not report a result for it.
func TestRunCancelsWorkflowWithLostLease(t *testing.T) {
	shortLease(t)
	engine := &blockingBackend{destroyed: make(chan struct{})}
	var b backend.Backend = engine

	client := rpcmocks.NewMockPeer(t)
	client.EXPECT().Next(mock.Anything, mock.Anything).Return(&rpc.Workflow{
		ID:      "1",
		Timeout: 1,
		Config: &backend.Config{
			Stages: []*backend.Stage{
				{Steps: []*backend.Step{{Name: "build", UUID: "step-1", OnSuccess: true}}},
			},
		},
	}, nil).Once()
	client.EXPECT().Wait(mock.Anything, "1").RunAndReturn(func(ctx context.Context, _ string) error {
		<-ctx.Done()
		return nil
	}).Maybe()
	client.EXPECT().Init(mock.Anything, "1", mock.Anything).Return(nil).Once()
	client.EXPECT().Extend(mock.Anything, "1").Return(rpc.ErrNotAssigned)
	client.EXPECT().Update(mock.Anything, "1", mock.Anything).Return(nil).Maybe()
	client.EXPECT().EnqueueLog(mock.Anything).Maybe()
	// Done is not expected: the mock fails the test if it is called.

	runner := NewRunner(client, rpc.Filter{}, "test-host", &State{Metadata: map[string]Info{}}, &b)

	result := make(chan error, 1)
	go func() {
		_, err := runner.Run(context.Background(), context.Background())
		result <- err
	}()

	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the workflow kept running after its lease was lost")
	}
	select {
	case <-engine.destroyed:
	default:
		t.Fatal("the workflow's resources were not torn down")
	}
}
