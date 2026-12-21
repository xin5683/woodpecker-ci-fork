// Copyright 2021 Woodpecker Authors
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

package datastore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"codefloe.com/crowci/crow/v7/server/model"
)

// taskNotCanceled restricts the removal of the tasks of a deleted pipeline or
// repository to the tasks that are not marked as canceled. The database queue
// keeps the row of a canceled task as the cancel signal: an agent whose wait
// is served by another server learns of the cancel from that row, and takes a
// missing row for a workflow that ended by itself. The queue removes the row
// afterwards (TaskDeleteStale, TaskDeleteCancelledBefore).
const taskNotCanceled = "COALESCE(canceled, 0) = 0"

// TaskListMeta returns every task without its workflow payload (Data). The
// database queue scans the whole table several times a second per server, and
// the payload is most of each row while none of those scans read it; Data is
// loaded with TaskGetData only for the task that is actually handed out.
// Never write a task from this list back with TaskUpdate: that would store
// the empty Data.
func (s storage) TaskListMeta() ([]*model.Task, error) {
	tasks := make([]*model.Task, 0, perPage)
	return tasks, s.db.NewSelect().Model(&tasks).ExcludeColumn("data").Scan(context.Background())
}

// TaskGetData returns the workflow payload of one task, and false for found
// when the task no longer exists.
func (s storage) TaskGetData(id string) (data []byte, found bool, err error) {
	task := new(model.Task)
	err = s.db.NewSelect().Model(task).
		Column("data").
		Where("id = ?", id).
		Scan(context.Background())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return task.Data, true, nil
}

// TaskCountAssigned returns the number of assigned tasks per agent.
func (s storage) TaskCountAssigned() (map[int64]int, error) {
	var rows []struct {
		AgentID int64 `bun:"agent_id"`
		Count   int   `bun:"count"`
	}
	err := s.db.NewSelect().Model((*model.Task)(nil)).
		Column("agent_id").
		ColumnExpr("COUNT(*) AS count").
		Where("agent_id <> 0").
		Group("agent_id").
		Scan(context.Background(), &rows)
	if err != nil {
		return nil, err
	}
	counts := make(map[int64]int, len(rows))
	for _, row := range rows {
		counts[row.AgentID] = row.Count
	}
	return counts, nil
}

// TaskListPending returns only tasks whose corresponding workflows are still
// pending, running, or blocked (awaiting approval).
// This prevents completed tasks from being reloaded into the queue on server
// restart. Blocked workflows are paused awaiting human approval — their tasks
// must be preserved until ApproveWorkflow/DeclineWorkflow/ExpireWorkflow runs,
// otherwise a server restart while a gate is pending would permanently lose
// the task and the workflow would never dispatch.
// Each task also carries its workflow's approval gate, which the tasks table
// does not store.
func (s storage) TaskListPending() ([]*model.Task, error) {
	tasks := make([]*model.Task, 0, perPage)
	// Join tasks with workflows to filter by workflow state.
	// Task.ID is a string representation of Workflow.ID, so we cast
	// tasks.id to integer rather than workflows.id to text. This avoids
	// MySQL "Illegal mix of collations" errors that occur when CAST(...
	// AS CHAR) produces a string with the connection default collation
	// while the tasks.id column may use a different collation.
	err := s.db.NewSelect().Model(&tasks).
		ColumnExpr("?TableColumns, workflows.requires_approval, workflows.approval_state").
		Join("INNER JOIN workflows ON workflows.id = "+s.castAsInteger("task.id")).
		Where("workflows.state IN (?, ?, ?)", model.StatusPending, model.StatusRunning, model.StatusBlocked).
		Scan(context.Background())
	return tasks, err
}

func (s storage) TaskInsert(task *model.Task) error {
	// only Insert set auto created ID back to object
	_, err := s.db.NewInsert().Model(task).Exec(context.Background())
	return err
}

func (s storage) TaskUpdate(task *model.Task) error {
	_, err := s.db.NewUpdate().Model(task).WherePK().Exec(context.Background())
	return err
}

// TaskUpdateDepStatus writes only the task's dependency statuses. Unlike
// TaskUpdate it is safe on a task from TaskListMeta, and it cannot overwrite an
// agent assignment another server made since the task was read.
func (s storage) TaskUpdateDepStatus(task *model.Task) error {
	_, err := s.db.NewUpdate().Model(task).Column("dependencies_status").WherePK().Exec(context.Background())
	return err
}

func (s storage) TaskDelete(id string) error {
	return wrapDelete(s.db.NewDelete().Model((*model.Task)(nil)).Where("id = ?", id).Exec(context.Background()))
}

func (s storage) TaskAtomicAssign(taskID string, agentID int64) (bool, error) {
	// Atomically assign task to agent only if it's currently unassigned (agent_id = 0)
	res, err := s.db.NewUpdate().Model((*model.Task)(nil)).
		Set("agent_id = ?", agentID).
		Set("lease_renewed_at = ?", time.Now().Unix()).
		Where("id = ?", taskID).
		Where("agent_id = 0").
		Exec(context.Background())
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	// Return true if exactly one row was affected (successful assignment)
	return affected == 1, nil
}

func (s storage) TaskAtomicClaim(taskID string, agentID int64) (*model.Task, error) {
	// Atomically claim a task for adoption if it was previously assigned to this agent.
	// This is HA-safe because we check that agent_id matches the requesting agent.
	task := new(model.Task)
	err := s.db.NewSelect().Model(task).
		Where("id = ?", taskID).
		Where("agent_id = ?", agentID).
		Scan(context.Background())
	if err != nil {
		if wrapGet(err) != nil {
			return nil, nil // Task doesn't exist or belongs to a different agent
		}
		return nil, err
	}
	return task, nil
}

func (s storage) TaskAtomicResetOrphan(taskID string, expectedAgentID int64) (bool, error) {
	res, err := s.db.NewUpdate().Model((*model.Task)(nil)).
		Set("agent_id = 0").
		Set("lease_renewed_at = 0").
		Where("id = ?", taskID).
		Where("agent_id = ?", expectedAgentID).
		Exec(context.Background())
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	return affected == 1, nil
}

func (s storage) TaskGetCancelled(id string) (bool, bool, error) {
	task := new(model.Task)
	err := s.db.NewSelect().Model(task).
		Column("canceled").
		Where("id = ?", id).
		Scan(context.Background())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, false, nil // not found
		}
		return false, false, err
	}
	return task.Canceled != 0, true, nil
}

func (s storage) TaskSetCancelled(id string) error {
	_, err := s.db.NewUpdate().Model((*model.Task)(nil)).
		Set("canceled = ?", 1).
		Set("canceled_at = ?", time.Now().Unix()).
		Where("id = ?", id).
		Exec(context.Background())
	return err
}

// TaskRenewLease records that agentID still runs the task and reports whether
// the task is assigned to it. A task assigned to another agent, or no longer
// queued, is left unchanged.
func (s storage) TaskRenewLease(taskID string, agentID int64) (bool, error) {
	res, err := s.db.NewUpdate().Model((*model.Task)(nil)).
		Set("lease_renewed_at = ?", time.Now().Unix()).
		Where("id = ?", taskID).
		Where("agent_id = ?", agentID).
		Exec(context.Background())
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	if affected == 1 {
		return true, nil
	}
	// MySQL reports 0 rows affected when renewing within the same unix second.
	if s.driver == DriverMysql {
		return s.TaskGetAgentID(taskID, agentID)
	}
	return false, nil
}

func (s storage) TaskGetAgentID(taskID string, agentID int64) (bool, error) {
	exists, err := s.db.NewSelect().Model((*model.Task)(nil)).
		Where("id = ?", taskID).
		Where("agent_id = ?", agentID).
		Exists(context.Background())
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (s storage) TaskDeleteCancelledBefore(cancelledBefore int64) error {
	_, err := s.db.NewDelete().Model((*model.Task)(nil)).
		Where("canceled = ?", 1).
		Where("canceled_at > 0").
		Where("canceled_at < ?", cancelledBefore).
		Exec(context.Background())
	return err
}

// TaskDeleteStale removes task rows whose corresponding workflows are no longer
// pending, running, or blocked (i.e. completed, failed, skipped, declined) or
// whose workflows don't exist at all. This handles cleanup after DB connection
// failures where Done() couldn't delete the task row, and ensures a clean state
// when transitioning from single-instance (memory queue) to HA mode (database
// queue).
//
// Blocked workflows are intentionally preserved: they are paused awaiting human
// approval and their tasks must survive until ApproveWorkflow/DeclineWorkflow/
// ExpireWorkflow runs. Deleting a Blocked workflow's task row here would cause
// the workflow to never dispatch after approval, because the periodic
// TaskDeleteStale sweep (~every 30s) would race the user's approval action.
func (s storage) TaskDeleteStale() (int64, error) {
	// Delete tasks that have no matching workflow or whose workflow is not active.
	// Uses a subquery to find task IDs with active workflows, then deletes the rest.
	// This approach works across SQLite, PostgreSQL, and MySQL.
	res, err := s.db.NewDelete().Model((*model.Task)(nil)).
		Where(s.castAsInteger("task.id")+" NOT IN (SELECT w.id FROM workflows AS w WHERE w.state IN (?, ?, ?))",
			model.StatusPending, model.StatusRunning, model.StatusBlocked).
		Exec(context.Background())
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}
