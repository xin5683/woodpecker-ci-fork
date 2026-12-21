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
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"codefloe.com/crowci/crow/v7/server/model"
)

// PushDeviceRegister inserts the device or, when its token exists, gives the
// row to d's user and refreshes it. A concurrent insert of the same token can
// hit the unique index, so a failed attempt is retried once and then finds
// the row.
func (s storage) PushDeviceRegister(d *model.PushDevice) error {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		if err = s.pushDeviceUpsert(d); err == nil {
			return nil
		}
	}
	return err
}

func (s storage) pushDeviceUpsert(d *model.PushDevice) error {
	return s.db.RunInTx(context.Background(), nil, func(ctx context.Context, tx bun.Tx) error {
		now := time.Now().Unix()
		existing := new(model.PushDevice)
		err := tx.NewSelect().Model(existing).Where("token = ?", d.Token).Scan(ctx)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			d.ID = 0
			d.Created, d.Updated = now, now
			_, err = tx.NewInsert().Model(d).Exec(ctx)
			return err
		case err != nil:
			return err
		}
		d.ID = existing.ID
		d.Created, d.Updated = existing.Created, now
		_, err = tx.NewUpdate().Model(d).
			Column("user_id", "platform", "name", "updated").
			WherePK().
			Exec(ctx)
		return err
	})
}

func (s storage) PushDeviceDelete(userID int64, token string) error {
	_, err := s.db.NewDelete().Model((*model.PushDevice)(nil)).
		Where("user_id = ?", userID).
		Where("token = ?", token).
		Exec(context.Background())
	return err
}

func (s storage) PushDeviceDeleteToken(token string) error {
	_, err := s.db.NewDelete().Model((*model.PushDevice)(nil)).
		Where("token = ?", token).
		Exec(context.Background())
	return err
}

func (s storage) PushDeviceListByUser(userID int64) ([]*model.PushDevice, error) {
	devices := []*model.PushDevice{}
	err := s.db.NewSelect().Model(&devices).
		Where("user_id = ?", userID).
		Order("id ASC").
		Scan(context.Background())
	return devices, err
}

func (s storage) PushDeviceUserIDs() ([]int64, error) {
	var ids []int64
	err := s.db.NewSelect().Model((*model.PushDevice)(nil)).
		Distinct().
		Column("user_id").
		Order("user_id ASC").
		Scan(context.Background(), &ids)
	return ids, err
}
