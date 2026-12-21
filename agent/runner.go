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

// waitForHost holds the workflow until the host gate lets it through. While
// it waits, the workflow's lease is renewed and a cancel ends the wait, so a
// held workflow neither looks abandoned nor ignores its cancel button. The
// workflow's own timeout only starts afterwards.
func (r *Runner) waitForHost(ctxMeta context.Context, workflowID string, logger zerolog.Logger) (release func()) {
	if r.hostGate == nil {
		return func() {}
	}
	waitCtx, stop := context.WithCancelCause(ctxMeta)
	defer stop(nil)

	go func() {
		if err := r.client.Wait(waitCtx, workflowID); err != nil && waitCtx.Err() == nil {
			stop(err)
		}
	}()
	go func() {
		for {
			select {
			case <-waitCtx.Done():
				return
			case <-time.After(constant.TaskTimeout / 3):
				if err := r.client.Extend(waitCtx, workflowID); err != nil && waitCtx.Err() == nil {
					logger.Error().Err(err).Msg("extending pipeline deadline failed")
				}
			}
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

	//nolint:contextcheck // like the workflow, the wait is not tied to the poll's context
	releaseHost := r.waitForHost(ctxMeta, workflow.ID, logger)
	defer releaseHost()

	workflowCtx, cancel := context.WithTimeout(ctxMeta, timeout)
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

	go func() {
		for {
			select {
			case <-workflowCtx.Done():
				logger.Debug().Msg("pipeline done")
				return

			case <-time.After(constant.TaskTimeout / 3):
				logger.Debug().Msg("pipeline lease renewed")
				if err := r.client.Extend(workflowCtx, workflow.ID); err != nil {
					log.Error().Err(err).Msg("extending pipeline deadline failed")
				}
			}
		}
	}()

	state := rpc.WorkflowState{}
	state.Started = time.Now().Unix()

	err = r.client.Init(runnerCtx, workflow.ID, state)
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
		pipeline.WithTracer(r.createTracer(ctxMeta, logger, workflow)),
		pipeline.WithBackend(*r.backend),
		pipeline.WithDescription(map[string]string{
			"workflow_id":     workflow.ID,
			"repo":            repoName,
			"pipeline_number": pipelineNumber,
		}),
	).Run(runnerCtx)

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

	workflowCtx, cancel := context.WithTimeout(ctxMeta, timeout)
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

	go func() {
		for {
			select {
			case <-workflowCtx.Done():
				logger.Debug().Msg("pipeline done")
				return

			case <-time.After(constant.TaskTimeout / 3):
				logger.Debug().Msg("pipeline lease renewed")
				if err := r.client.Extend(workflowCtx, workflow.ID); err != nil {
					log.Error().Err(err).Msg("extending pipeline deadline failed")
				}
			}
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
		pipeline.WithTracer(r.createTracer(ctxMeta, logger, workflow)),
		pipeline.WithBackend(*r.backend),
		pipeline.WithAdoptedSteps(adoptedSteps(workflow.AdoptedSteps)),
		pipeline.WithDescription(map[string]string{
			"workflow_id":     workflow.ID,
			"repo":            repoName,
			"pipeline_number": pipelineNumber,
			"adopted":         "true",
		}),
	).RunAdopted(runnerCtx)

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
