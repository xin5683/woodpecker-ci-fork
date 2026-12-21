// Copyright 2026 Crow CI Authors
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

package pipeline

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	"codefloe.com/crowci/crow/v7/server/store"
)

// queueSampleRetention covers the longest period the queue page offers.
const queueSampleRetention = 73 * time.Hour

// QueuedCount returns how many tasks wait for an agent.
// Tasks whose approval gate is active wait for a person, and canceled ones only
// stay in the database queue until a cleaner removes them, so neither counts.
// A gate only becomes active once its dependencies are done, like on the page.
func QueuedCount(info queue.InfoT) int {
	count := 0
	for _, list := range [][]*model.Task{info.Pending, info.WaitingOnDeps} {
		for _, task := range list {
			gated := task.RequiresApproval && task.ApprovalState == model.ApprovalPending
			if task.Canceled == 0 && !gated {
				count++
			}
		}
	}
	return count
}

// RecordQueueSample stores the current size of the queue and drops samples no
// period shows any more. History cannot be rebuilt from workflows, as they do
// not record when they were queued. A failure only leaves a gap in the chart.
func RecordQueueSample(ctx context.Context, s store.Store, q queue.Queue, now time.Time) {
	if info := q.Info(ctx); !info.Failed {
		sample := &model.QueueSample{Time: now.Truncate(time.Minute).Unix(), Queued: QueuedCount(info)}
		if err := s.QueueSampleCreate(sample); err != nil {
			log.Error().Err(err).Msg("queue history: could not record a sample")
		}
	}
	if err := s.QueueSampleDeleteBefore(now.Add(-queueSampleRetention).Unix()); err != nil {
		log.Error().Err(err).Msg("queue history: could not remove old samples")
	}
}

// QueueBacklog returns the most tasks queued at once during each of the given
// number of equal steps between from and to, so that a short burst stays
// visible over a long period. Steps without samples stay empty rather than
// claim the queue was empty while the server was down.
func QueueBacklog(samples []*model.QueueSample, from, to time.Time, steps int) model.QueueHistory {
	start := from.Unix()
	step := max((to.Unix()-start)/int64(steps), 1)

	points := make([]model.QueueHistoryPoint, steps)
	for i := range points {
		points[i].Time = start + int64(i)*step
	}
	for _, sample := range samples {
		i := (sample.Time - start) / step
		if sample.Time < start || i >= int64(steps) {
			continue
		}
		if peak := points[i].Queued; peak == nil || sample.Queued > *peak {
			points[i].Queued = &sample.Queued
		}
	}
	return model.QueueHistory{Step: step, Points: points}
}
