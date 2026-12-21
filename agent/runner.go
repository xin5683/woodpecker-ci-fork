// Copyright 2022 Woodpecker Authors
// Copyright 2018 Drone.IO Inc.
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
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc/metadata"

	agentrpc "codefloe.com/crowci/crow/v7/agent/rpc"
	"codefloe.com/crowci/crow/v7/pipeline"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
	"codefloe.com/crowci/crow/v7/shared/constant"
	"codefloe.com/crowci/crow/v7/shared/utils"
)

type Runner struct {
	client     rpc.Peer
	filter     rpc.Filter
	hostname   string
	counter    *State
	backend    *backend.Backend
	hostGate   HostGate
	logWriters sync.Map
}

// HostGate holds workflows until the host they run on has room for them in
// the budget it shares with other agents, including agents of other servers.
type HostGate interface {
	// Acquire blocks until one more workflow fits the host budget, and
	// returns the function that gives its room back. It returns early with
	// an error when ctx is done.
	Acquire(ctx context.Context) (release func(), err error)
	// Claim books a workflow that already runs, such as an adopted one,
	// without waiting, and returns the function that gives its room back.
	Claim() (release func())
}

// SetHostGate makes the runner hold workflows until their host has room.
func (r *Runner) SetHostGate(gate HostGate) {
	r.hostGate = gate
}

var (
	// The interval at which the agent renews a workflow's lease.
	leaseRenewInterval = constant.TaskTimeout / 3
	// The time the agent keeps running a workflow without a successful
	// renewal, leaseCutoff, stays a renewal period short of the server's
	// constant.LeaseTimeout, so the agent gives the workflow up before the
	// server hands it to another agent.
	leaseCutoff = constant.LeaseTimeout - constant.TaskTimeout
)

// errLeaseLost is the cause of a workflow context the agent ended because it
// no longer holds the workflow's lease.
var errLeaseLost = errors.New("lost the workflow's lease")

// keepLease renews the workflow's lease until ctx ends. It calls lose when
// the server reports the workflow is no longer this agent's, or when no
// renewal succeeded for leaseCutoff: by then the server has given the
// workflow, or is about to give it, to another agent, and running it on
// would run it twice.
func (r *Runner) keepLease(ctx context.Context, workflowID string, logger zerolog.Logger, lose context.CancelCauseFunc) {
	renewed := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(leaseRenewInterval):
		}

		// A renewal that only gets through after the cutoff is too late, and
		// the client retries an unreachable server until its context ends.
		extendCtx, cancel := context.WithDeadline(ctx, renewed.Add(leaseCutoff))
		err := r.client.Extend(extendCtx, workflowID)
		if err == nil {
			err = extendCtx.Err()
		}
		cancel()
		if ctx.Err() != nil {
			return
		}

		switch {
		case err == nil:
			renewed = time.Now()
			logger.Debug().Msg("pipeline lease renewed")
			continue
		case errors.Is(err, agentrpc.ErrAgentShuttingDown):
			// Workflows are preserved for adoption when the agent stops; the
			// next agent reclaims the lease.
			return
		case errors.Is(err, rpc.ErrNotAssigned):
			logger.Error().Err(err).Msg("server no longer assigns the workflow to this agent, canceling it")
			lose(fmt.Errorf("%w: %w", errLeaseLost, err))
			return
		}

		if since := time.Since(renewed); since >= leaseCutoff {
			logger.Error().Err(err).Dur("since_last_renewal", since).
				Msg("could not renew the workflow's lease before the server gives it to another agent, canceling it")
			lose(fmt.Errorf("%w: last renewed %s ago", errLeaseLost, since.Round(time.Second)))
			return
		}
		logger.Error().Err(err).Msg("extending pipeline deadline failed")
	}
}

// workflowLease is the agent's hold on a workflow it runs.
type workflowLease struct {
	// ctx ends when the lease is lost, or when the workflow is over.
	ctx     context.Context
	lose    context.CancelCauseFunc
	stop    context.CancelCauseFunc
	stopped chan struct{}
}

// holdLease keeps the workflow's lease until stopRenewing or release is
// called.
func (r *Runner) holdLease(parent context.Context, workflowID string, logger zerolog.Logger) *workflowLease {
	ctx, lose := context.WithCancelCause(parent)
	keepCtx, stop := context.WithCancelCause(ctx)
	lease := &workflowLease{ctx: ctx, lose: lose, stop: stop, stopped: make(chan struct{})}
	go func() {
		defer close(lease.stopped)
		r.keepLease(keepCtx, workflowID, logger, lose)
	}()
	return lease
}

// stopRenewing stops renewing the lease once the workflow has run, so a
// failed renewal no longer counts, and waits until renewal has stopped.
func (l *workflowLease) stopRenewing() {
	l.stop(nil)
	<-l.stopped
}

// release stops renewing the lease and ends its context.
func (l *workflowLease) release() {
	l.stopRenewing()
	l.lose(nil)
}

// lost returns why the lease was lost, or nil while the agent holds it.
func (l *workflowLease) lost() error {
	if cause := context.Cause(l.ctx); errors.Is(cause, errLeaseLost) {
		return cause
	}
	return nil
}

// bind returns a context that also ends when the lease is lost.
func (l *workflowLease) bind(ctx context.Context) (context.Context, func()) {
	bound, cancel := context.WithCancelCause(ctx)
	stopAfter := context.AfterFunc(l.ctx, func() { cancel(context.Cause(l.ctx)) })
	return bound, func() {
		stopAfter()
		cancel(nil)
	}
}

// waitForHost holds the workflow until the host gate lets it through. While
// it waits, a cancel ends the wait, so a held workflow does not ignore its
// cancel button; the caller keeps the lease and ends ctx when it is lost. The
// workflow's own timeout only starts afterwards.
func (r *Runner) waitForHost(ctx context.Context, workflowID string, logger zerolog.Logger) (release func()) {
	if r.hostGate == nil {
		return func() {}
	}
	waitCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	go func() {
		if err := r.client.Wait(waitCtx, workflowID); err != nil && waitCtx.Err() == nil {
			stop(err)
		}
	}()

	release, err := r.hostGate.Acquire(waitCtx)
	if err != nil {
		// Canceled while waiting: the run below sees the cancel and ends.
		logger.Debug().Err(err).Msg("stopped waiting for room on the host")
		return func() {}
	}
	return release
}

func NewRunner(workEngine rpc.Peer, f rpc.Filter, h string, state *State, backend *backend.Backend) Runner {
	return Runner{
		client:   workEngine,
		filter:   f,
		hostname: h,
		counter:  state,
		backend:  backend,
	}
}

// Run polls for one workflow and executes it. The first return value reports
// whether a workflow was actually picked up, so the caller can tell "this
// runner ran a workflow" from "this runner waited around" — the distinction
// the agent's workflow lifetime budget is accounted in. A poll that found an
// empty queue or failed returns false.
func (r *Runner) Run(runnerCtx, shutdownCtx context.Context) (bool, error) { //nolint:contextcheck
	log.Trace().Msg("request next execution")

	meta, _ := metadata.FromOutgoingContext(runnerCtx)
	ctxMeta := metadata.NewOutgoingContext(context.Background(), meta)

	// get the next workflow from the queue
	workflow, err := r.client.Next(runnerCtx, r.filter)
	if err != nil {
		return false, err
	}
	if workflow == nil {
		return false, nil
	}

	timeout := time.Hour
	if minutes := workflow.Timeout; minutes != 0 {
		timeout = time.Duration(minutes) * time.Minute
	}

	repoName := extractRepositoryName(workflow.Config)       // hack
	pipelineNumber := extractPipelineNumber(workflow.Config) // hack

	r.counter.Add(
		workflow.ID,
		timeout,
		repoName,
		pipelineNumber,
	)
	defer r.counter.Done(workflow.ID)

	logger := log.With().
		Str("repo", repoName).
		Str("pipeline", pipelineNumber).
		Str("workflow_id", workflow.ID).
		Logger()

	logger.Debug().Msg("received execution")

	// The lease is kept from here, so a workflow held back by the host gate
	// does not look abandoned either, until the workflow has run.
	//nolint:contextcheck // like the workflow, the lease is not tied to the poll's context
	lease := r.holdLease(ctxMeta, workflow.ID, logger)
	defer lease.release()

	//nolint:contextcheck // like the workflow, the wait is not tied to the poll's context
	releaseHost := r.waitForHost(lease.ctx, workflow.ID, logger)
	defer releaseHost()

	if err := lease.lost(); err != nil {
		logger.Warn().Err(err).Msg("lost the workflow while waiting for room on the host, not running it")
		return true, nil
	}

	workflowCtx, cancel := context.WithTimeout(lease.ctx, timeout)
	defer cancel()

	// Add sigterm support for internal context.
	// Required when the pipeline is terminated by external signals
	// like kubernetes.
	workflowCtx = utils.WithContextSigtermCallback(workflowCtx, func() {
		logger.Error().Msg("Received sigterm termination signal")
	})

	var canceled atomic.Bool
	go func() {
		logger.Debug().Msg("listen for cancel signal")

		if err := r.client.Wait(workflowCtx, workflow.ID); err != nil {
			canceled.Store(true)
			logger.Warn().Err(err).Msg("cancel signal received")
			cancel()
		} else {
			logger.Debug().Msg("done listening for cancel signal")
		}
	}()

	state := rpc.WorkflowState{}
	state.Started = time.Now().Unix()

	// Init retries an unreachable server, so it also gives up with the lease.
	initCtx, stopInit := lease.bind(runnerCtx)
	err = r.client.Init(initCtx, workflow.ID, state)
	stopInit()
	if err != nil {
		logger.Error().Err(err).Msg("workflow initialization failed")
		// TODO: should we return here?
	}

	// Run only returns once every log and trace callback it triggered has
	// returned — including on the cancel path, where it joins the abandoned step
	// goroutines during teardown. The runner therefore never has to wait for
	// in-flight uploads itself.
	//nolint:contextcheck
	err = pipeline.New(workflow.Config,
		pipeline.WithContext(workflowCtx),
		pipeline.WithTaskUUID(fmt.Sprint(workflow.ID)),
		pipeline.WithLogger(r.createLogger(logger, workflow)),
		pipeline.WithProgress(r.createProgressLogger(workflow)),
		pipeline.WithTracer(r.createTracer(lease.ctx, logger, workflow)),
		pipeline.WithBackend(*r.backend),
		pipeline.WithDescription(map[string]string{
			"workflow_id":     workflow.ID,
			"repo":            repoName,
			"pipeline_number": pipelineNumber,
		}),
	).Run(runnerCtx)

	lease.stopRenewing()
	state.Finished = time.Now().Unix()

	if errors.Is(err, pipeline.ErrCancel) {
		canceled.Store(true)
	} else if canceled.Load() {
		err = errors.Join(err, pipeline.ErrCancel)
	}

	if err != nil {
		state.Error = err.Error()
	}

	logger.Debug().
		Str("error", state.Error).
		Bool("canceled", canceled.Load()).
		Msg("workflow finished")

	// If workflows are being preserved for adoption, don't report Done to server.
	// The workflow isn't actually done - it will be picked up by the restarted agent.
	if pipeline.ShouldPreserveWorkflows() {
		logger.Info().Msg("workflow preserved for adoption, skipping Done() call")
		return true, nil
	}

	if err := lease.lost(); err != nil {
		logger.Warn().Err(err).Msg("workflow belongs to another agent now, skipping Done() call")
		return true, nil
	}

	logger.Debug().
		Str("error", state.Error).
		Msg("updating workflow status")

	doneCtx := runnerCtx
	if doneCtx.Err() != nil {
		doneCtx = shutdownCtx
	}
	if err := r.client.Done(doneCtx, workflow.ID, state); err != nil {
		logger.Error().Err(err).Msg("updating workflow status failed")
	} else {
		logger.Debug().Msg("updating workflow status complete")
	}

	return true, nil
}

func extractRepositoryName(config *backend.Config) string {
	if len(config.Stages) == 0 || len(config.Stages[0].Steps) == 0 {
		return ""
	}
	return config.Stages[0].Steps[0].Environment["CI_REPO"]
}

func extractPipelineNumber(config *backend.Config) string {
	if len(config.Stages) == 0 || len(config.Stages[0].Steps) == 0 {
		return ""
	}
	return config.Stages[0].Steps[0].Environment["CI_PIPELINE_NUMBER"]
}

// RunAdopted resumes monitoring of an adopted workflow (from a previous agent instance).
// Unlike Run, this skips fetching a new workflow and uses RunAdopted which doesn't recreate containers.
func (r *Runner) RunAdopted(runnerCtx, shutdownCtx context.Context, workflow *rpc.Workflow, taskUUID string) error { //nolint:contextcheck
	timeout := time.Hour
	if minutes := workflow.Timeout; minutes != 0 {
		timeout = time.Duration(minutes) * time.Minute
	}

	repoName := extractRepositoryName(workflow.Config)
	pipelineNumber := extractPipelineNumber(workflow.Config)

	// Register the build under its taskUUID, not workflow.ID. The counter feeds
	// State.ActiveTaskUUIDs(), which the stale-resource reaper matches against the
	// LabelTaskUUID stamped on every container, volume, and network. For an adopted
	// workflow taskUUID and workflow.ID are distinct identifiers, and the resources
	// carry taskUUID; keying by workflow.ID would leave them unmatched, so the reaper
	// could reclaim this build's workspace volume and step containers during the brief
	// between-steps window where it has no running container to protect it.
	r.counter.Add(
		taskUUID,
		timeout,
		repoName,
		pipelineNumber,
	)
	defer r.counter.Done(taskUUID)

	// An adopted workflow already runs, so it is booked on the host without
	// waiting.
	if r.hostGate != nil {
		defer r.hostGate.Claim()()
	}

	logger := log.With().
		Str("repo", repoName).
		Str("pipeline", pipelineNumber).
		Str("workflow_id", workflow.ID).
		Str("task_uuid", taskUUID).
		Bool("adopted", true).
		Logger()

	logger.Info().Msg("resuming adopted workflow")

	meta, _ := metadata.FromOutgoingContext(runnerCtx)
	ctxMeta := metadata.NewOutgoingContext(context.Background(), meta)

	//nolint:contextcheck // like the workflow, the lease is not tied to the runner's context
	lease := r.holdLease(ctxMeta, workflow.ID, logger)
	defer lease.release()

	workflowCtx, cancel := context.WithTimeout(lease.ctx, timeout)
	defer cancel()

	// Add sigterm support for internal context.
	workflowCtx = utils.WithContextSigtermCallback(workflowCtx, func() {
		logger.Error().Msg("Received sigterm termination signal")
	})

	var canceled atomic.Bool
	go func() {
		logger.Debug().Msg("listen for cancel signal")

		if err := r.client.Wait(workflowCtx, workflow.ID); err != nil {
			canceled.Store(true)
			logger.Warn().Err(err).Msg("cancel signal received")
			cancel()
		} else {
			logger.Debug().Msg("done listening for cancel signal")
		}
	}()

	state := rpc.WorkflowState{}
	state.Started = time.Now().Unix()

	// Don't call Init for adopted workflows - they were already initialized
	// The server already knows about this workflow

	// See Run: RunAdopted likewise joins its step goroutines before returning, so
	// no log or trace upload can still be in flight here.
	//nolint:contextcheck
	err := pipeline.New(workflow.Config,
		pipeline.WithContext(workflowCtx),
		pipeline.WithTaskUUID(taskUUID),
		pipeline.WithLogger(r.createLogger(logger, workflow)),
		pipeline.WithProgress(r.createProgressLogger(workflow)),
		pipeline.WithTracer(r.createTracer(lease.ctx, logger, workflow)),
		pipeline.WithBackend(*r.backend),
		pipeline.WithAdoptedSteps(adoptedSteps(workflow.AdoptedSteps)),
		pipeline.WithDescription(map[string]string{
			"workflow_id":     workflow.ID,
			"repo":            repoName,
			"pipeline_number": pipelineNumber,
			"adopted":         "true",
		}),
	).RunAdopted(runnerCtx)

	lease.stopRenewing()
	state.Finished = time.Now().Unix()

	if errors.Is(err, pipeline.ErrCancel) {
		canceled.Store(true)
	} else if canceled.Load() {
		err = errors.Join(err, pipeline.ErrCancel)
	}

	if err != nil {
		state.Error = err.Error()
	}

	logger.Debug().
		Str("error", state.Error).
		Bool("canceled", canceled.Load()).
		Msg("adopted workflow finished")

	if err := lease.lost(); err != nil {
		logger.Warn().Err(err).Msg("workflow belongs to another agent now, skipping Done() call")
		return nil
	}

	logger.Debug().
		Str("error", state.Error).
		Msg("updating workflow status")

	doneCtx := runnerCtx
	if doneCtx.Err() != nil {
		doneCtx = shutdownCtx
	}
	if err := r.client.Done(doneCtx, workflow.ID, state); err != nil {
		logger.Error().Err(err).Msg("updating workflow status failed")
	} else {
		logger.Debug().Msg("updating workflow status complete")
	}

	return nil
}

// adoptedSteps converts the server's record of the steps of an adopted
// workflow for the pipeline runtime. It returns nil when the server did not
// report them.
func adoptedSteps(steps map[string]rpc.AdoptedStep) map[string]pipeline.AdoptedStep {
	if steps == nil {
		return nil
	}
	adopted := make(map[string]pipeline.AdoptedStep, len(steps))
	for uuid, step := range steps {
		record := pipeline.AdoptedStep{Finished: step.Finished}
		if step.Finished && step.Failed {
			if step.Error != "" {
				record.Err = errors.New(step.Error)
			} else {
				record.Err = &pipeline.ExitError{UUID: uuid, Code: step.ExitCode}
			}
		}
		adopted[uuid] = record
	}
	return adopted
}
