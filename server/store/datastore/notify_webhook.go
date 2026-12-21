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

func (s storage) NotifyWebhookCreate(w *model.NotifyWebhook) error {
	_, err := s.db.NewInsert().Model(w).Exec(context.Background())
	return err
}

func (s storage) NotifyWebhookGet(id int64) (*model.NotifyWebhook, error) {
	w := new(model.NotifyWebhook)
	return w, wrapGet(s.db.NewSelect().Model(w).Where("id = ?", id).Scan(context.Background()))
}

func (s storage) NotifyWebhookUpdate(w *model.NotifyWebhook) error {
	_, err := s.db.NewUpdate().Model(w).WherePK().Exec(context.Background())
	return err
}

func (s storage) NotifyWebhookSetDelivery(id, at int64, status int, errMsg string) error {
	_, err := s.db.NewUpdate().Model((*model.NotifyWebhook)(nil)).
		Set("last_delivery = ?", at).
		Set("last_status = ?", status).
		Set("last_error = ?", model.TruncateNotifyWebhookError(errMsg)).
		Where("id = ?", id).
		Exec(context.Background())
	return err
}

func (s storage) NotifyWebhookClaimSend(id int64, key string) (bool, error) {
	res, err := s.db.NewUpdate().Model((*model.NotifyWebhook)(nil)).
		Set("last_sent = ?", key).
		Where("id = ?", id).
		Where("last_sent <> ?", key).
		Exec(context.Background())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s storage) NotifyWebhookDelete(id int64) error {
	return wrapDelete(s.db.NewDelete().Model((*model.NotifyWebhook)(nil)).Where("id = ?", id).Exec(context.Background()))
}

func (s storage) NotifyWebhookListRepo(repoID int64) ([]*model.NotifyWebhook, error) {
	hooks := make([]*model.NotifyWebhook, 0)
	return hooks, s.db.NewSelect().Model(&hooks).Where("repo_id = ?", repoID).Order("id").Scan(context.Background())
}

func (s storage) NotifyWebhookListOrg(orgID int64) ([]*model.NotifyWebhook, error) {
	hooks := make([]*model.NotifyWebhook, 0)
	return hooks, s.db.NewSelect().Model(&hooks).Where("org_id = ? AND repo_id = 0", orgID).Order("id").Scan(context.Background())
}

func (s storage) NotifyWebhookListForRepo(repo *model.Repo) ([]*model.NotifyWebhook, error) {
	hooks := make([]*model.NotifyWebhook, 0)
	q := s.db.NewSelect().Model(&hooks)
	if repo.OrgID != 0 {
		q = q.Where("repo_id = ? OR (org_id = ? AND repo_id = 0)", repo.ID, repo.OrgID)
	} else {
		q = q.Where("repo_id = ?", repo.ID)
	}
	return hooks, q.Order("id").Scan(context.Background())
}

func (s storage) NotifyWebhookListAll() ([]*model.NotifyWebhook, error) {
	hooks := make([]*model.NotifyWebhook, 0)
	return hooks, s.db.NewSelect().Model(&hooks).Order("id").Scan(context.Background())
}
