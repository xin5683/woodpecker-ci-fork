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

package datastore

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestQueueSamples(t *testing.T) {
	store, closer := newTestStore(t, new(model.QueueSample))
	defer closer()

	assert.NoError(t, store.QueueSampleCreate(&model.QueueSample{Time: 300, Queued: 3}))
	assert.NoError(t, store.QueueSampleCreate(&model.QueueSample{Time: 100, Queued: 1}))
	assert.NoError(t, store.QueueSampleCreate(&model.QueueSample{Time: 200, Queued: 0}))
	// A second sample for the same moment keeps the first one.
	assert.NoError(t, store.QueueSampleCreate(&model.QueueSample{Time: 300, Queued: 9}))

	samples, err := store.QueueSampleList(200)
	assert.NoError(t, err)
	assert.Len(t, samples, 2)
	assert.Equal(t, int64(200), samples[0].Time)
	assert.Equal(t, 0, samples[0].Queued)
	assert.Equal(t, 3, samples[1].Queued)

	assert.NoError(t, store.QueueSampleDeleteBefore(300))
	samples, err = store.QueueSampleList(0)
	assert.NoError(t, err)
	assert.Len(t, samples, 1)
}
