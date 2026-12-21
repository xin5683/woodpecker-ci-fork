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
	"codefloe.com/crowci/crow/v7/server/store/types"
)

// AppLoginCodeCreate stores a pending app sign-in code.
func (s storage) AppLoginCodeCreate(code *model.AppLoginCode) error {
	_, err := s.db.NewInsert().Model(code).Exec(context.Background())
	return err
}

// AppLoginCodeCount counts the codes that expire after now, of all users and
// of userID.
func (s storage) AppLoginCodeCount(userID, now int64) (all, ofUser int64, err error) {
	ctx := context.Background()
	n, err := s.db.NewSelect().Model((*model.AppLoginCode)(nil)).
		Where("expires > ?", now).
		Count(ctx)
	if err != nil {
		return 0, 0, err
	}
	m, err := s.db.NewSelect().Model((*model.AppLoginCode)(nil)).
		Where("expires > ?", now).
		Where("user_id = ?", userID).
		Count(ctx)
	if err != nil {
		return 0, 0, err
	}
	return n, m, nil
}

// AppLoginCodeConsume deletes the code with codeHash and returns it. Of two
// concurrent calls for one code only one gets it, because only one delete
// removes the row. It returns types.RecordNotExist when the code is unknown,
// already consumed or expired at now; an expired code is deleted as well.
func (s storage) AppLoginCodeConsume(codeHash string, now int64) (*model.AppLoginCode, error) {
	ctx := context.Background()
	code := new(model.AppLoginCode)
	if err := wrapGet(s.db.NewSelect().Model(code).Where("code_hash = ?", codeHash).Scan(ctx)); err != nil {
		return nil, err
	}
	res, err := s.db.NewDelete().Model((*model.AppLoginCode)(nil)).Where("code_hash = ?", codeHash).Exec(ctx)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n != 1 {
		return nil, types.RecordNotExist
	}
	if code.Expires <= now {
		return nil, types.RecordNotExist
	}
	return code, nil
}

// AppLoginCodeDeleteExpired removes the codes that expired at or before now.
func (s storage) AppLoginCodeDeleteExpired(now int64) error {
	_, err := s.db.NewDelete().Model((*model.AppLoginCode)(nil)).
		Where("expires <= ?", now).
		Exec(context.Background())
	return err
}
