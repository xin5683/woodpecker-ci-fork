export interface Task {
  id: string;
  pid: number;
  name: string;
  labels: Record<string, string>;
  dependencies: string[];
  dep_status: Record<string, string>;
  run_on: string[];
  agent_id: number;
  agent_name: string;
  pipeline_id: number;
  pipeline_number: number;
  repo_id: number;
  pipeline_created: number; // Unix timestamp when the pipeline was created
  pipeline_started: number; // Unix timestamp when the pipeline started running (0 if not started)
  stuck_reason?: QueueStuckReason;
  awaiting_approval?: boolean;
  placement?: QueuePlacement;
}

// Why no agent has taken a pending task yet; pending tasks without it can start right away.
export interface QueuePlacement {
  reason: QueuePlacementReason;
  /** task labels no agent offers, for no_agent */
  missing_labels?: Record<string, string>;
  /** how many agents could run the task if they were available */
  agent_count: number;
  /** some of those agents, or the autoscalers that can start one */
  agents?: string[];
}

export type QueuePlacementReason = 'no_agent' | 'agents_offline' | 'agents_disabled' | 'agents_busy' | 'autoscaler';

export interface QueueAgent {
  id: number;
  name: string;
  running: number;
  capacity: number;
  last_contact: number;
  workflow_polling_healthy: boolean;
  no_schedule: boolean;
}

// blocked: waits on dependencies that left the queue without succeeding
// waited_too_long: waited longer than the server's stuck threshold
export type QueueStuckReason = 'blocked' | 'waited_too_long';

export interface QueueStats {
  worker_count: number;
  pending_count: number;
  waiting_on_deps_count: number;
  running_count: number;
  completed_count: number;
}

export interface QueueInfo {
  pending: Task[];
  waiting_on_deps: Task[];
  running: Task[];
  agents: QueueAgent[];
  stats: QueueStats;
  paused: boolean;
  stuck_threshold: number; // seconds, 0 when the age check is disabled
}

// The most workflows queued at once during each step, oldest first.
export interface QueueHistory {
  /** length of one point in seconds */
  step: number;
  /** queued is null for a step without samples, as the server did not run */
  points: { time: number; queued: number | null }[];
}

export interface QueueCancelTasksResponse {
  canceled: number;
  failed: Record<string, string> | null;
}

export interface StuckWorkflow {
  name: string;
  reason: QueueStuckReason;
}

// A pipeline the current user triggered with workflows stuck in the queue.
export interface StuckPipeline {
  repo_id: number;
  repo_full_name: string;
  pipeline_number: number;
  created: number;
  workflows: StuckWorkflow[];
}
