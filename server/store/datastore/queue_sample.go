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
	"context"

	"codefloe.com/crowci/crow/v7/server/model"
)

// QueueSampleCreate records a sample. A new leader may sample the same moment
// as the previous one, in which case the first sample stays.
func (s storage) QueueSampleCreate(sample *model.QueueSample) error {
	_, err := s.db.NewInsert().Model(sample).Ignore().Exec(context.Background())
	return err
}

// QueueSampleList gets the samples since the given time, oldest first.
func (s storage) QueueSampleList(after int64) ([]*model.QueueSample, error) {
	samples := make([]*model.QueueSample, 0)
	return samples, s.db.NewSelect().Model(&samples).
		Where("time >= ?", after).
		Order("time ASC").
		Scan(context.Background())
}

// QueueSampleDeleteBefore removes the samples older than the given time.
func (s storage) QueueSampleDeleteBefore(before int64) error {
	_, err := s.db.NewDelete().Model((*model.QueueSample)(nil)).
		Where("time < ?", before).
		Exec(context.Background())
	return err
}
