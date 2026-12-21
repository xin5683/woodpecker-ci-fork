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
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/queue"
	queue_mocks "codefloe.com/crowci/crow/v7/server/queue/mocks"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func TestQueuedCount(t *testing.T) {
	info := queue.InfoT{
		Pending: []*model.Task{{ID: "1"}, {ID: "2", Canceled: 1}, {ID: "3", AgentID: 0}},
		WaitingOnDeps: []*model.Task{
			{ID: "4"},
			{ID: "5", RequiresApproval: true, ApprovalState: model.ApprovalPending},
			{ID: "6", RequiresApproval: true, ApprovalState: model.ApprovalApproved},
			// The gate only activates once its dependencies are done.
			{ID: "7", RequiresApproval: true, Dependencies: []string{"4"}},
		},
		Running: []*model.Task{{ID: "8", AgentID: 1}},
	}

	assert.Equal(t, 5, QueuedCount(info))
}

func TestRecordQueueSample(t *testing.T) {
	now := time.Unix(1_800_000_090, 0)
	want := &model.QueueSample{Time: 1_800_000_060, Queued: 1}

	t.Run("records the size and removes old samples", func(t *testing.T) {
		q := queue_mocks.NewMockQueue(t)
		q.On("Info", mock.Anything).Return(queue.InfoT{Pending: []*model.Task{{ID: "1"}}})
		s := store_mocks.NewMockStore(t)
		s.On("QueueSampleCreate", want).Return(nil).Once()
		s.On("QueueSampleDeleteBefore", now.Add(-73*time.Hour).Unix()).Return(nil).Once()

		RecordQueueSample(t.Context(), s, q, now)
	})

	t.Run("a queue that could not be read is not an empty queue", func(t *testing.T) {
		q := queue_mocks.NewMockQueue(t)
		q.On("Info", mock.Anything).Return(queue.InfoT{Failed: true})
		s := store_mocks.NewMockStore(t)
		s.On("QueueSampleDeleteBefore", mock.Anything).Return(nil).Once()

		RecordQueueSample(t.Context(), s, q, now)

		s.AssertNotCalled(t, "QueueSampleCreate", mock.Anything)
	})

	t.Run("still removes old samples after a failed write", func(t *testing.T) {
		q := queue_mocks.NewMockQueue(t)
		q.On("Info", mock.Anything).Return(queue.InfoT{Pending: []*model.Task{{ID: "1"}}})
		s := store_mocks.NewMockStore(t)
		s.On("QueueSampleCreate", want).Return(errors.New("database is gone")).Once()
		s.On("QueueSampleDeleteBefore", mock.Anything).Return(nil).Once()

		RecordQueueSample(t.Context(), s, q, now)
	})
}

func TestQueueBacklog(t *testing.T) {
	from := time.Unix(1000, 0)
	to := time.Unix(1400, 0)
	sample := func(at int64, queued int) *model.QueueSample { return &model.QueueSample{Time: at, Queued: queued} }
	number := func(value int) *int { return &value }

	tests := []struct {
		name    string
		samples []*model.QueueSample
		want    []*int
	}{
		{name: "no samples leave every step empty", want: []*int{nil, nil, nil, nil}},
		{
			name:    "a step keeps its peak, not its last value",
			samples: []*model.QueueSample{sample(1010, 2), sample(1020, 9), sample(1030, 1)},
			want:    []*int{number(9), nil, nil, nil},
		},
		{
			name:    "an empty queue differs from a server that did not run",
			samples: []*model.QueueSample{sample(1010, 0), sample(1310, 4)},
			want:    []*int{number(0), nil, nil, number(4)},
		},
		{
			name:    "a sample on a boundary belongs to the step it starts",
			samples: []*model.QueueSample{sample(1100, 5)},
			want:    []*int{nil, number(5), nil, nil},
		},
		{
			name:    "samples outside the period are ignored",
			samples: []*model.QueueSample{sample(999, 5), sample(1400, 5)},
			want:    []*int{nil, nil, nil, nil},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			history := QueueBacklog(tt.samples, from, to, 4)

			assert.Equal(t, int64(100), history.Step)
			assert.Equal(t, int64(1000), history.Points[0].Time)
			got := make([]*int, 0, len(history.Points))
			for _, point := range history.Points {
				got = append(got, point.Queued)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
