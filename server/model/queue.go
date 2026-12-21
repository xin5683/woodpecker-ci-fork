package model

import "github.com/uptrace/bun"

// QueueTask represents a task in the queue with additional API-specific fields.
type QueueTask struct {
	Task
	PipelineNumber  int64  `json:"pipeline_number"`
	AgentName       string `json:"agent_name"`
	PipelineCreated int64  `json:"pipeline_created"` // Unix timestamp when the pipeline was created
	PipelineStarted int64  `json:"pipeline_started"` // Unix timestamp when the pipeline started running (0 if not started)
	// StuckReason is "blocked" when the task waits on dependencies that left
	// the queue without succeeding, "waited_too_long" when it has waited past
	// the stuck threshold, and empty otherwise.
	StuckReason string `json:"stuck_reason,omitempty"`
	// AwaitingApproval is true while the task is held by an approval gate.
	AwaitingApproval bool `json:"awaiting_approval,omitempty"`
	// Placement says why no agent has taken a pending task; it is nil for
	// tasks an agent could take right now and for tasks that are not pending.
	Placement *QueuePlacement `json:"placement,omitempty"`
}

// QueuePlacement explains why no agent has taken a pending task.
type QueuePlacement struct {
	// Reason is one of the PlacementReason constants.
	Reason string `json:"reason"`
	// MissingLabels holds the task labels no agent satisfies, for "no_agent".
	MissingLabels map[string]string `json:"missing_labels,omitempty"`
	// AgentCount is how many agents could run the task if they were available.
	AgentCount int `json:"agent_count"`
	// Agents names some of those agents, or the autoscalers that can start one.
	Agents []string `json:"agents,omitempty"`
} //	@name	QueuePlacement

// QueueAgent is an agent as the queue page shows it.
type QueueAgent struct {
	ID                     int64  `json:"id"`
	Name                   string `json:"name"`
	Running                int    `json:"running"`
	Capacity               int32  `json:"capacity"`
	LastContact            int64  `json:"last_contact"`
	WorkflowPollingHealthy bool   `json:"workflow_polling_healthy"`
	NoSchedule             bool   `json:"no_schedule"`
} //	@name	QueueAgent

// QueueInfo represents the response structure for queue information API.
type QueueInfo struct {
	Pending       []QueueTask  `json:"pending"`
	WaitingOnDeps []QueueTask  `json:"waiting_on_deps"`
	Running       []QueueTask  `json:"running"`
	Agents        []QueueAgent `json:"agents"`
	Stats         struct {
		WorkerCount        int `json:"worker_count"`
		PendingCount       int `json:"pending_count"`
		WaitingOnDepsCount int `json:"waiting_on_deps_count"`
		RunningCount       int `json:"running_count"`
	} `json:"stats"`
	Paused bool `json:"paused"`
	// StuckThreshold is how long, in seconds, a task may wait before it
	// counts as stuck; 0 when the age check is disabled.
	StuckThreshold int64 `json:"stuck_threshold"`
} //	@name	QueueInfo

// Reasons a pending task has not been taken by an agent.
const (
	// PlacementNoAgent means no registered agent accepts the task's labels.
	PlacementNoAgent = "no_agent"
	// PlacementAgentsOffline means the agents that accept the task are offline.
	PlacementAgentsOffline = "agents_offline"
	// PlacementAgentsDisabled means the agents that accept the task are disabled.
	PlacementAgentsDisabled = "agents_disabled"
	// PlacementAgentsBusy means the agents that accept the task have no free slot.
	PlacementAgentsBusy = "agents_busy"
	// PlacementAutoscaler means no agent can take the task yet, but an autoscaler can start one.
	PlacementAutoscaler = "autoscaler"
)

// QueueSample records how many workflows were queued at one moment.
type QueueSample struct {
	bun.BaseModel `bun:"table:queue_samples"`

	Time   int64 `bun:"time,pk"`
	Queued int   `bun:"queued"`
}

// QueueHistory is the size of the queue over time.
type QueueHistory struct {
	// Step is the length of one point in seconds.
	Step   int64               `json:"step"`
	Points []QueueHistoryPoint `json:"points"`
} //	@name	QueueHistory

// QueueHistoryPoint is the most workflows queued at once during one step.
type QueueHistoryPoint struct {
	Time int64 `json:"time"`
	// Queued is null for a step without samples, as the server did not run.
	Queued *int `json:"queued"`
} //	@name	QueueHistoryPoint

// QueueCancelTasksRequest is the body of a batch cancel of queue tasks.
type QueueCancelTasksRequest struct {
	TaskIDs []string `json:"task_ids"`
} //	@name	QueueCancelTasksRequest

// QueueCancelTasksResponse reports the tasks a batch cancel failed for.
type QueueCancelTasksResponse struct {
	Canceled int               `json:"canceled"`
	Failed   map[string]string `json:"failed"`
} //	@name	QueueCancelTasksResponse

// StuckWorkflow is a queued workflow that is not making progress.
type StuckWorkflow struct {
	Name string `json:"name"`
	// Reason is "blocked" or "waited_too_long", see QueueTask.StuckReason.
	Reason string `json:"reason"`
} //	@name	StuckWorkflow

// StuckPipeline lists the stuck workflows of one pipeline for its author.
type StuckPipeline struct {
	RepoID         int64           `json:"repo_id"`
	RepoFullName   string          `json:"repo_full_name"`
	PipelineNumber int64           `json:"pipeline_number"`
	Created        int64           `json:"created"`
	Workflows      []StuckWorkflow `json:"workflows"`
} //	@name	StuckPipeline
