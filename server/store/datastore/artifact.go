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

	"github.com/uptrace/bun"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func (s storage) ArtifactCreate(entry *model.Artifact) error {
	_, err := s.db.NewInsert().Model(entry).Exec(context.Background())
	if isUniqueViolation(err) {
		return types.ErrConflict
	}
	return err
}

func (s storage) ArtifactGet(id int64) (*model.Artifact, error) {
	entry := new(model.Artifact)
	return entry, wrapGet(s.db.NewSelect().Model(entry).Where("id = ?", id).Scan(context.Background()))
}

func (s storage) ArtifactFind(workflowID int64, name string) (*model.Artifact, error) {
	entry := new(model.Artifact)
	return entry, wrapGet(s.db.NewSelect().Model(entry).
		Where("workflow_id = ? AND name = ?", workflowID, name).
		Scan(context.Background()))
}

func (s storage) ArtifactList(repoID, pipelineID int64, p *model.ListOptions) ([]*model.Artifact, error) {
	entries := []*model.Artifact{}
	q := s.db.NewSelect().Model(&entries).
		Where("repo_id = ?", repoID).
		Where("committed = ?", true).
		Order("id DESC")
	if pipelineID != 0 {
		q = q.Where("pipeline_id = ?", pipelineID)
	}
	return entries, s.paginate(q, p).Scan(context.Background())
}

// whereArtifact applies filter to a query on artifacts.
func whereArtifact(q *bun.SelectQuery, filter model.ArtifactFilter) *bun.SelectQuery {
	if filter.RepoID != 0 {
		q = q.Where("repo_id = ?", filter.RepoID)
	}
	if filter.PipelineID != 0 {
		q = q.Where("pipeline_id = ?", filter.PipelineID)
	}
	if filter.OrgID != 0 {
		q = q.Where("repo_id IN ("+orgRepos+")", bun.List([]int64{filter.OrgID}))
	}
	return q
}

func (s storage) ArtifactListAll(filter model.ArtifactFilter) ([]*model.Artifact, error) {
	entries := []*model.Artifact{}
	return entries, whereArtifact(s.db.NewSelect().Model(&entries), filter).Scan(context.Background())
}

func (s storage) ArtifactListStale(now, pendingBefore int64, limit int) ([]*model.Artifact, error) {
	entries := []*model.Artifact{}
	return entries, s.db.NewSelect().Model(&entries).
		Where("(committed = ? AND expires <= ?) OR (committed = ? AND created <= ?)", true, now, false, pendingBefore).
		Order("id ASC").
		Limit(int64(limit)).
		Scan(context.Background())
}

func (s storage) ArtifactSize(filter model.ArtifactFilter) (int64, error) {
	var size int64
	return size, whereArtifact(s.db.NewSelect().Model((*model.Artifact)(nil)), filter).
		ColumnExpr("COALESCE(SUM(size), 0)").
		Scan(context.Background(), &size)
}

func (s storage) artifactSizes() *bun.SelectQuery {
	return s.db.NewSelect().
		TableExpr("artifacts AS a").
		Join("JOIN repos AS r ON r.id = a.repo_id").
		ColumnExpr("COALESCE(SUM(a.size), 0) AS size").
		ColumnExpr("COUNT(*) AS entries").
		ColumnExpr("COUNT(DISTINCT a.repo_id) AS repos")
}

func (s storage) ArtifactSizesByOrg() ([]*model.BuildCacheSize, error) {
	sizes := []*model.BuildCacheSize{}
	return sizes, s.artifactSizes().
		ColumnExpr("r.org_id AS org_id").
		GroupExpr("r.org_id").
		Scan(context.Background(), &sizes)
}

func (s storage) ArtifactSizesByRepo(orgID int64) ([]*model.BuildCacheSize, error) {
	sizes := []*model.BuildCacheSize{}
	return sizes, s.artifactSizes().
		ColumnExpr("a.repo_id AS repo_id").
		Where("r.org_id = ?", orgID).
		GroupExpr("a.repo_id").
		Scan(context.Background(), &sizes)
}

func (s storage) ArtifactUpdate(entry *model.Artifact) error {
	_, err := s.db.NewUpdate().Model(entry).WherePK().Exec(context.Background())
	return err
}

func (s storage) ArtifactDelete(id int64) error {
	return wrapDelete(s.db.NewDelete().Model((*model.Artifact)(nil)).Where("id = ?", id).Exec(context.Background()))
}
