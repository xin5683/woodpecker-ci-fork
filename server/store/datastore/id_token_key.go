// Copyright 2026 Crow Authors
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

func (s storage) IDTokenKeyList() ([]*model.IDTokenKey, error) {
	keys := make([]*model.IDTokenKey, 0)
	err := s.db.NewSelect().Model(&keys).Order("active_from ASC", "id ASC").Scan(context.Background())
	return keys, err
}

func (s storage) IDTokenKeyCreate(key *model.IDTokenKey) error {
	_, err := s.db.NewInsert().Model(key).Exec(context.Background())
	return err
}

func (s storage) IDTokenKeyUpdate(key *model.IDTokenKey) error {
	_, err := s.db.NewUpdate().Model(key).WherePK().Exec(context.Background())
	return err
}

func (s storage) IDTokenKeyDelete(id int64) error {
	_, err := s.db.NewDelete().Model((*model.IDTokenKey)(nil)).Where("id = ?", id).Exec(context.Background())
	return err
}
