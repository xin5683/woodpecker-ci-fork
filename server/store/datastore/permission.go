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
	"errors"
	"fmt"

	"github.com/uptrace/bun"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func (s storage) PermFind(user *model.User, repo *model.Repo) (*model.Perm, error) {
	perm := new(model.Perm)
	return perm, wrapGet(s.db.NewSelect().Model(perm).
		Where("user_id = ? AND repo_id = ?", user.ID, repo.ID).
		Scan(context.Background()))
}

func (s storage) PermUpsert(perm *model.Perm) error {
	return s.db.RunInTx(context.Background(), nil, func(ctx context.Context, tx bun.Tx) error {
		return s.permUpsert(ctx, tx, perm)
	})
}

func (s storage) permUpsert(ctx context.Context, db bun.IDB, perm *model.Perm) error {
	if perm.RepoID == 0 && perm.Repo == nil {
		return fmt.Errorf("could not determine repo for permission: %v", perm)
	}

	// lookup repo based on name or forge ID if possible
	if perm.RepoID == 0 && perm.Repo != nil {
		r, err := s.getRepoNameFallback(ctx, db, perm.Repo.ForgeID, perm.Repo.ForgeRemoteID, perm.Repo.FullName)
		if err != nil {
			return err
		}
		perm.RepoID = r.ID
	}

	existing := new(model.Perm)
	err := wrapGet(db.NewSelect().Model(existing).
		Where("user_id = ? AND repo_id = ?", perm.UserID, perm.RepoID).
		Scan(ctx))
	if err != nil && !errors.Is(err, types.RecordNotExist) {
		return err
	}

	if err == nil {
		// A sync from a single repo never takes membership away, only the
		// login sync of the forge's repo list does, and only the user hides
		// or shows a repo.
		perm.Member = perm.Member || existing.Member
		perm.Hidden = existing.Hidden
		_, err = db.NewUpdate().Model(perm).
			Where("user_id = ? AND repo_id = ?", perm.UserID, perm.RepoID).
			Exec(ctx)
	} else {
		_, err = db.NewInsert().Model(perm).Exec(ctx)
	}
	return err
}

// PermSetHidden hides a repo from the user's repo list or shows it again.
func (s storage) PermSetHidden(userID, repoID int64, hidden bool) error {
	res, err := s.db.NewUpdate().Model((*model.Perm)(nil)).
		Set("hidden = ?", hidden).
		Where("user_id = ? AND repo_id = ?", userID, repoID).
		Exec(context.Background())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return types.RecordNotExist
	}
	return nil
}

// PermResetMembership takes membership away from the user's permissions for
// repos of the forge that are not in memberRepoIDs, the forge's own list of
// the user's repos.
func (s storage) PermResetMembership(userID, forgeID int64, memberRepoIDs []int64) error {
	q := s.db.NewUpdate().Model((*model.Perm)(nil)).
		Set("member = ?", false).
		Where("user_id = ?", userID).
		Where("member = ?", true).
		Where("repo_id IN (SELECT id FROM repos WHERE forge_id = ?)", forgeID)
	if len(memberRepoIDs) > 0 {
		q = q.Where("repo_id NOT IN (?)", bun.List(memberRepoIDs))
	}
	_, err := q.Exec(context.Background())
	return err
}
