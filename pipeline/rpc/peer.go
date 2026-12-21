// Copyright 2021 Woodpecker Authors
// Copyright 2011 Drone.IO Inc.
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
	"time"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// ErrNotAssigned reports that the server no longer counts a workflow as
// assigned to the calling agent.
var ErrNotAssigned = errors.New("workflow is not assigned to this agent")

// Remote update modes an agent reports on registration, see AgentInfo.RemoteUpdate.
const (
	// RemoteUpdateRestart drains the agent and exits when the server asks it to restart.
	RemoteUpdateRestart = "restart"
	// RemoteUpdateOff ignores restart requests.
	RemoteUpdateOff = "off"
	// RemoteUpdateDefault leaves the choice to the server's
	// CROW_AGENT_REMOTE_UPDATE_DEFAULT: the agent restarts when asked, and the
	// server asks only if its default allows restarts. Older servers treat it
	// like RemoteUpdateOff.
	RemoteUpdateDefault = "default"
)

type (
	// HealthResponse is the server's answer to a health report.
	HealthResponse struct {
		// DockerCleanup is set for Docker agents only.
		DockerCleanup *DockerCleanupConfig `json:"docker_cleanup,omitempty"`
		// RestartRequested asks the agent to finish its workflows and exit so
		// its supervisor restarts it, see AgentInfo.RemoteUpdate.
		RestartRequested bool `json:"restart_requested,omitempty"`
	}

	// DockerCleanupConfig holds cleanup configuration sent from server to agent.
	DockerCleanupConfig struct {
		Enabled               bool  `json:"enabled"`
		StaleThresholdSeconds int64 `json:"stale_threshold_seconds"`
		IntervalSeconds       int64 `json:"interval_seconds"`
		RunNow                bool  `json:"run_now"`
	}

	// DockerCleanupResult holds cleanup results sent from agent to server.
	DockerCleanupResult struct {
		ContainersFound   int64  `json:"containers_found"`
		ContainersRemoved int64  `json:"containers_removed"`
		NetworksFound     int64  `json:"networks_found"`
		NetworksRemoved   int64  `json:"networks_removed"`
		VolumesFound      int64  `json:"volumes_found"`
		VolumesRemoved    int64  `json:"volumes_removed"`
		Success           bool   `json:"success"`
		Error             string `json:"error"`
		DurationMs        int64  `json:"duration_ms"`
		Manual            bool   `json:"manual"`
	}

	// Filter defines filters for fetching items from the queue.
	Filter struct {
		Labels map[string]string `json:"labels"`
	}

	// StepState defines the step state.
	StepState struct {
		StepUUID  string `json:"step_uuid"`
		Started   int64  `json:"started"`
		Finished  int64  `json:"finished"`
		Exited    bool   `json:"exited"`
		ExitCode  int    `json:"exit_code"`
		Error     string `json:"error"`
		Preparing bool   `json:"preparing"`
	}

	// WorkflowState defines the workflow state.
	WorkflowState struct {
		Started  int64  `json:"started"`
		Finished int64  `json:"finished"`
		Error    string `json:"error"`
	}

	// Workflow defines the workflow execution details.
	Workflow struct {
		ID      string          `json:"id"`
		Config  *backend.Config `json:"config"`
		Timeout int64           `json:"timeout"`
		// AdoptedSteps holds what the server recorded for each step, keyed by
		// step UUID. Only ClaimTask fills it, and only servers speaking protocol
		// 23 or later do; it is nil otherwise.
		AdoptedSteps map[string]AdoptedStep `json:"-"`
	}

	// AdoptedStep is the server's record of a step of a workflow an agent
	// adopts after a restart.
	AdoptedStep struct {
		Finished bool
		// Failed, ExitCode and Error describe the outcome of a finished step.
		Failed   bool
		ExitCode int
		Error    string
	}

	Version struct {
		GrpcVersion   int32  `json:"grpc_version,omitempty"`
		ServerVersion string `json:"server_version,omitempty"`
		// ProtocolVersion and MinAgentProtocolVersion are normalized, so servers
		// predating protocol negotiation report GrpcVersion for both.
		ProtocolVersion         int32 `json:"protocol_version,omitempty"`
		MinAgentProtocolVersion int32 `json:"min_agent_protocol_version,omitempty"`
	}

	// AgentInfo represents all the metadata that should be known about an agent.
	AgentInfo struct {
		Version       string            `json:"version"`
		BuildDate     string            `json:"build_date"`
		Platform      string            `json:"platform"`
		Backend       string            `json:"backend"`
		Capacity      int               `json:"capacity"`
		CustomLabels  map[string]string `json:"custom_labels"`
		LimitMem      int64             `json:"limit_mem"`
		LimitCPUQuota int64             `json:"limit_cpu_quota"`
		// HostCPUs and HostMem describe the machine running the workloads, which
		// is not necessarily the machine running the agent process (e.g. when the
		// agent talks to a remote Docker daemon). Zero means unknown.
		HostCPUs int32 `json:"host_cpus"`
		HostMem  int64 `json:"host_mem"`
		// HostCPUModel is the model name of that machine's CPU, empty when unknown.
		HostCPUModel string `json:"host_cpu_model"`
		// ProtocolVersion is the agent's protocol version, see proto.Version.
		// Zero means an agent predating protocol negotiation.
		ProtocolVersion int32 `json:"protocol_version"`
		// RemoteUpdate is the agent's remote update mode: RemoteUpdateRestart,
		// RemoteUpdateOff or RemoteUpdateDefault. Agents predating
		// RemoteUpdateDefault report an empty mode when they ignore restart requests.
		RemoteUpdate string `json:"remote_update"`
		// HostCapacity is the budget shared with the other agents on the same
		// host. Nil means an agent predating host capacities.
		HostCapacity *HostCapacity `json:"host_capacity,omitempty"`
	}

	// HostCapacity is the resource budget of the host an agent runs its
	// workloads on, and what one workflow of that agent reserves from it.
	// Agents reporting the same Group and Machine share the budget. An empty
	// Group means the host defines no budget. Machine is the host's machine
	// id, reported even without a budget, empty when the host has none.
	// MachineName is the host's hostname as the backend sees it, which names
	// the host when its host file sets no id.
	HostCapacity struct {
		Group       string `json:"group"`
		Machine     string `json:"machine"`
		MachineName string `json:"machine_name"`
		// Instance is the agent's entry in the host's usage ledger, Usage the
		// entries of the other agents in the same group.
		Instance          string      `json:"instance"`
		Usage             []HostUsage `json:"usage"`
		BudgetMem         int64       `json:"budget_mem"`
		BudgetMilliCPUs   int64       `json:"budget_milli_cpus"`
		WorkflowMem       int64       `json:"workflow_mem"`
		WorkflowMilliCPUs int64       `json:"workflow_milli_cpus"`
	}

	// HostUsage is what one agent on a host currently runs, as recorded in
	// the host's usage ledger.
	HostUsage struct {
		Instance  string `json:"instance"`
		Workflows int64  `json:"workflows"`
		Mem       int64  `json:"mem"`
		MilliCPUs int64  `json:"milli_cpus"`
	}
)

// Peer defines a peer-to-peer connection.
type Peer interface {
	// Version returns the server- & grpc-version
	Version(c context.Context) (*Version, error)

	// Next returns the next workflow in the queue
	Next(c context.Context, f Filter) (*Workflow, error)

	// Wait blocks until the workflow is complete
	Wait(c context.Context, workflowID string) error

	// Init signals the workflow is initialized
	Init(c context.Context, workflowID string, state WorkflowState) error

	// Done signals the workflow is complete
	Done(c context.Context, workflowID string, state WorkflowState) error

	// Extend extends the workflow deadline. It returns an error wrapping
	// ErrNotAssigned when the server no longer counts the workflow as this
	// agent's, for example because it gave the workflow to another agent.
	Extend(c context.Context, workflowID string) error

	// Update updates the step state
	Update(c context.Context, workflowID string, state StepState) error

	// EnqueueLog queues the step log entry for delayed sending
	EnqueueLog(logEntry *LogEntry)

	// RegisterAgent register our agent to the server
	RegisterAgent(ctx context.Context, info AgentInfo) (int64, string, error)

	// UnregisterAgent unregister our agent from the server
	UnregisterAgent(ctx context.Context) error

	// RetireAgent flushes workflow logs and permanently retires this agent.
	RetireAgent(ctx context.Context) error

	// ReportHealth reports health status of the agent to the server and receives config
	ReportHealth(c context.Context) (*HealthResponse, error)

	// ReportDockerCleanup sends Docker cleanup results to the server
	ReportDockerCleanup(c context.Context, result DockerCleanupResult) error

	// SetReregistrationHandler sets a callback to re-register the agent when not found on server
	SetReregistrationHandler(handler func(context.Context) error)

	// SetWorkflowPollingHealthy marks workflow polling as healthy or unhealthy
	SetWorkflowPollingHealthy(healthy bool)

	// SetHostCapacity sets the host capacity sent with the following health
	// reports, so the server picks up changes to the host file
	SetHostCapacity(capacity HostCapacity)

	// SetMaxErrorDuration overrides how long the client retries gRPC calls
	// before returning ErrAgentRestartRequired.
	SetMaxErrorDuration(d time.Duration)

	// ClaimTask attempts to claim an orphaned workflow task for adoption after agent restart.
	// Returns the workflow if successfully claimed, nil if the task couldn't be claimed.
	ClaimTask(c context.Context, taskID string) (*Workflow, error)
}
