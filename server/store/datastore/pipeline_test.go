// Copyright 2022 Woodpecker Authors
// Copyright 2018 Drone.IO Inc.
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
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	errorTypes "codefloe.com/crowci/crow/v7/pipeline/errors/types"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestGetPipelinesByIDs(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Step), new(model.Pipeline))
	defer closer()

	repo := &model.Repo{UserID: 1, FullName: "bradrydzewski/test", Owner: "bradrydzewski", Name: "test"}
	assert.NoError(t, store.CreateRepo(repo))
	first := &model.Pipeline{RepoID: repo.ID, Status: model.StatusPending}
	second := &model.Pipeline{RepoID: repo.ID, Status: model.StatusPending}
	third := &model.Pipeline{RepoID: repo.ID, Status: model.StatusPending}
	assert.NoError(t, store.CreatePipeline(first))
	assert.NoError(t, store.CreatePipeline(second))
	assert.NoError(t, store.CreatePipeline(third))

	pipelines, err := store.GetPipelinesByIDs([]int64{first.ID, third.ID, third.ID + 100})
	assert.NoError(t, err)
	ids := make([]int64, 0, len(pipelines))
	for _, p := range pipelines {
		ids = append(ids, p.ID)
	}
	assert.ElementsMatch(t, []int64{first.ID, third.ID}, ids)

	pipelines, err = store.GetPipelinesByIDs(nil)
	assert.NoError(t, err)
	assert.Empty(t, pipelines)
}

func TestPipelines(t *testing.T) {
	repo := &model.Repo{
		UserID:   1,
		FullName: "bradrydzewski/test",
		Owner:    "bradrydzewski",
		Name:     "test",
	}

	store, closer := newTestStore(t, new(model.Repo), new(model.Step), new(model.Pipeline))
	defer closer()

	assert.NoError(t, store.CreateRepo(repo))

	// Fail when the repo is not existing
	pipeline := model.Pipeline{
		RepoID: 100,
		Status: model.StatusSuccess,
	}
	err := store.CreatePipeline(&pipeline)
	assert.Error(t, err)

	count, err := store.GetPipelineCount()
	assert.NoError(t, err)
	assert.Zero(t, count)

	// add pipeline
	pipeline = model.Pipeline{
		RepoID: repo.ID,
		Status: model.StatusSuccess,
		Commit: "85f8c029b902ed9400bc600bac301a0aadb144ac",
		Branch: "some-branch",
	}
	err = store.CreatePipeline(&pipeline)
	assert.NoError(t, err)
	assert.NotZero(t, pipeline.ID)
	assert.EqualValues(t, 1, pipeline.Number)
	assert.Equal(t, "85f8c029b902ed9400bc600bac301a0aadb144ac", pipeline.Commit)

	count, err = store.GetPipelineCount()
	assert.NoError(t, err)
	assert.NotZero(t, count)

	GetPipeline, err := store.GetPipeline(pipeline.ID)
	assert.NoError(t, err)
	assert.Equal(t, pipeline.ID, GetPipeline.ID)
	assert.Equal(t, pipeline.RepoID, GetPipeline.RepoID)
	assert.Equal(t, pipeline.Status, GetPipeline.Status)

	// update pipeline
	pipeline.Status = model.StatusRunning
	err1 := store.UpdatePipeline(&pipeline)
	GetPipeline, err2 := store.GetPipeline(pipeline.ID)
	assert.NoError(t, err1)
	assert.NoError(t, err2)
	assert.Equal(t, pipeline.ID, GetPipeline.ID)
	assert.Equal(t, pipeline.RepoID, GetPipeline.RepoID)
	assert.Equal(t, pipeline.Status, GetPipeline.Status)
	assert.Equal(t, pipeline.Number, GetPipeline.Number)

	pipeline2 := &model.Pipeline{
		RepoID: repo.ID,
		Status: model.StatusPending,
		Event:  model.EventPush,
		Branch: "main",
	}
	err2 = store.CreatePipeline(pipeline2, []*model.Step{}...)
	assert.NoError(t, err2)
	GetPipeline, err3 := store.GetPipelineNumber(&model.Repo{ID: 1}, pipeline2.Number)
	assert.NoError(t, err3)
	assert.Equal(t, pipeline2.ID, GetPipeline.ID)
	assert.Equal(t, pipeline2.RepoID, GetPipeline.RepoID)
	assert.Equal(t, pipeline2.Number, GetPipeline.Number)

	GetPipeline, err3 = store.GetPipelineLast(&model.Repo{ID: repo.ID}, pipeline2.Branch)
	assert.NoError(t, err3)
	assert.Equal(t, pipeline2.ID, GetPipeline.ID)
	assert.Equal(t, pipeline2.RepoID, GetPipeline.RepoID)
	assert.Equal(t, pipeline2.Number, GetPipeline.Number)
	assert.Equal(t, pipeline2.Status, GetPipeline.Status)

	pipeline3 := &model.Pipeline{
		RepoID: repo.ID,
		Status: model.StatusRunning,
		Branch: "main",
		Commit: "85f8c029b902ed9400bc600bac301a0aadb144aa",
	}
	err1 = store.CreatePipeline(pipeline3, []*model.Step{}...)
	assert.NoError(t, err1)

	GetPipeline, err4 := store.GetPipelineLastBefore(&model.Repo{ID: 1}, pipeline3.Branch, pipeline3.Number)
	assert.NoError(t, err4)
	assert.Equal(t, pipeline2.ID, GetPipeline.ID)
	assert.Equal(t, pipeline2.RepoID, GetPipeline.RepoID)
	assert.Equal(t, pipeline2.Number, GetPipeline.Number)
	assert.Equal(t, pipeline2.Status, GetPipeline.Status)
	assert.Equal(t, pipeline2.Branch, GetPipeline.Branch)
	assert.Equal(t, pipeline2.Commit, GetPipeline.Commit)
}

func TestPipelineListFilter(t *testing.T) {
	repo := &model.Repo{
		UserID:   1,
		FullName: "bradrydzewski/test",
		Owner:    "bradrydzewski",
		Name:     "test",
	}

	store, closer := newTestStore(t, new(model.Repo), new(model.Step), new(model.Pipeline))
	defer closer()

	assert.NoError(t, store.CreateRepo(repo))

	pipeline1 := &model.Pipeline{
		RepoID: repo.ID,
		Status: model.StatusFailure,
		Event:  model.EventCron,
		Ref:    "refs/heads/some-branch",
		Branch: "some-branch",
	}
	pipeline2 := &model.Pipeline{
		RepoID: repo.ID,
		Status: model.StatusSuccess,
		Event:  model.EventPull,
		Ref:    "refs/pull/32",
		Branch: "main",
	}
	err := store.CreatePipeline(pipeline1, []*model.Step{}...)
	assert.NoError(t, err)
	// Backdate pipeline1 so pipeline2 is strictly newer without sleeping.
	pipeline1.Created -= 10
	_, err = store.db.NewUpdate().Model(pipeline1).Column("created").WherePK().Exec(t.Context())
	assert.NoError(t, err)
	before := pipeline1.Created + 5
	err = store.CreatePipeline(pipeline2, []*model.Step{}...)
	assert.NoError(t, err)

	pipelines, err := store.GetPipelineList(&model.Repo{ID: 1}, &model.ListOptions{Page: 1, PerPage: 50}, nil)
	assert.NoError(t, err)
	assert.Len(t, pipelines, 2)
	assert.Equal(t, pipeline2.ID, pipelines[0].ID)
	assert.Equal(t, pipeline2.RepoID, pipelines[0].RepoID)
	assert.Equal(t, pipeline2.Status, pipelines[0].Status)

	pipelines, err = store.GetPipelineList(&model.Repo{ID: 1}, nil, &model.PipelineFilter{
		Branch: "main",
	})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, pipeline2.ID, pipelines[0].ID)

	pipelines, err = store.GetPipelineList(&model.Repo{ID: 1}, nil, &model.PipelineFilter{
		Events: []model.WebhookEvent{model.EventCron},
	})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, pipeline1.ID, pipelines[0].ID)

	pipelines, err = store.GetPipelineList(&model.Repo{ID: 1}, nil, &model.PipelineFilter{
		Events:      []model.WebhookEvent{model.EventCron, model.EventPull},
		RefContains: "32",
	})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, pipeline2.ID, pipelines[0].ID)

	pipelines, err3 := store.GetPipelineList(&model.Repo{ID: 1}, &model.ListOptions{Page: 1, PerPage: 50}, &model.PipelineFilter{Before: before})
	assert.NoError(t, err3)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, pipeline1.ID, pipelines[0].ID)
	assert.Equal(t, pipeline1.RepoID, pipelines[0].RepoID)

	pipelines, err = store.GetPipelineList(&model.Repo{ID: 1}, nil, &model.PipelineFilter{
		Status: model.StatusSuccess,
	})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, pipeline2.ID, pipelines[0].ID)
	assert.Equal(t, model.StatusSuccess, pipelines[0].Status)
}

func TestPipelineListFilterByCron(t *testing.T) {
	repo := &model.Repo{UserID: 1, FullName: "acme/gateway", Owner: "acme", Name: "gateway"}

	store, closer := newTestStore(t, new(model.Repo), new(model.Step), new(model.Pipeline))
	defer closer()

	assert.NoError(t, store.CreateRepo(repo))

	daily := &model.Pipeline{RepoID: repo.ID, Event: model.EventCron, Sender: "daily"}
	pages := &model.Pipeline{RepoID: repo.ID, Event: model.EventCron, Sender: "pages"}
	// A person can share a cron job's name, and only the job should match.
	push := &model.Pipeline{RepoID: repo.ID, Event: model.EventPush, Sender: "daily"}
	for _, pipeline := range []*model.Pipeline{daily, pages, push} {
		assert.NoError(t, store.CreatePipeline(pipeline, []*model.Step{}...))
	}

	pipelines, err := store.GetPipelineList(repo, nil, &model.PipelineFilter{CronNames: []string{"daily"}})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 1)
	assert.Equal(t, daily.ID, pipelines[0].ID)

	pipelines, err = store.GetPipelineList(repo, nil, &model.PipelineFilter{CronNames: []string{"daily", "pages"}})
	assert.NoError(t, err)
	assert.Len(t, pipelines, 2)
}

func TestGetPipelineBadge(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Pipeline))
	defer closer()

	const main, other = "main", "other"
	type run struct {
		branch string
		event  model.WebhookEvent
		status model.StatusValue
	}

	tests := []struct {
		name    string
		runs    []run
		want    int64
		wantErr error
	}{
		{
			name:    "no pipelines",
			wantErr: types.RecordNotExist,
		},
		{
			name: "latest push",
			runs: []run{
				{main, model.EventPush, model.StatusFailure},
				{main, model.EventPush, model.StatusSuccess},
			},
			want: 2,
		},
		{
			name: "cron run after a failed push",
			runs: []run{
				{main, model.EventPush, model.StatusFailure},
				{main, model.EventCron, model.StatusSuccess},
			},
			want: 2,
		},
		{
			name: "manual run after a failed push",
			runs: []run{
				{main, model.EventPush, model.StatusFailure},
				{main, model.EventManual, model.StatusSuccess},
			},
			want: 2,
		},
		{
			name: "repo without any push",
			runs: []run{
				{main, model.EventCron, model.StatusSuccess},
			},
			want: 1,
		},
		{
			name: "failed cron run after a successful push",
			runs: []run{
				{main, model.EventPush, model.StatusSuccess},
				{main, model.EventCron, model.StatusFailure},
			},
			want: 2,
		},
		{
			name: "pull requests carry the target branch and are ignored",
			runs: []run{
				{main, model.EventPush, model.StatusSuccess},
				{main, model.EventPull, model.StatusFailure},
				{main, model.EventPullEdited, model.StatusFailure},
				{main, model.EventPullMerged, model.StatusFailure},
				{main, model.EventPullClosed, model.StatusFailure},
			},
			want: 1,
		},
		{
			name: "tag, release and deployment runs are ignored",
			runs: []run{
				{main, model.EventPush, model.StatusSuccess},
				{main, model.EventTag, model.StatusFailure},
				{main, model.EventRelease, model.StatusFailure},
				{main, model.EventDeploy, model.StatusFailure},
			},
			want: 1,
		},
		{
			name: "runs on other branches are ignored",
			runs: []run{
				{main, model.EventPush, model.StatusSuccess},
				{other, model.EventCron, model.StatusFailure},
			},
			want: 1,
		},
		{
			name: "blocked runs are ignored",
			runs: []run{
				{main, model.EventPush, model.StatusSuccess},
				{main, model.EventManual, model.StatusBlocked},
			},
			want: 1,
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &model.Repo{
				UserID:   1,
				FullName: fmt.Sprintf("owner/repo-%d", i),
				Owner:    "owner",
				Name:     fmt.Sprintf("repo-%d", i),
			}
			require.NoError(t, store.CreateRepo(repo))

			for _, r := range tt.runs {
				require.NoError(t, store.CreatePipeline(&model.Pipeline{
					RepoID: repo.ID,
					Branch: r.branch,
					Event:  r.event,
					Status: r.status,
				}))
			}

			pipeline, err := store.GetPipelineBadge(repo, main)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, pipeline.Number)
		})
	}
}

func TestUpdatePipelineErrors(t *testing.T) {
	store, closer := newTestStore(t, new(model.Repo), new(model.Step), new(model.Pipeline))
	defer closer()

	repo := &model.Repo{UserID: 1, FullName: "acme/widgets", Owner: "acme", Name: "widgets"}
	require.NoError(t, store.CreateRepo(repo))
	pipeline := &model.Pipeline{RepoID: repo.ID, Status: model.StatusRunning}
	require.NoError(t, store.CreatePipeline(pipeline))

	// Another request finishes the pipeline after this copy was read.
	stale := *pipeline
	pipeline.Status = model.StatusSuccess
	pipeline.Finished = 1700000000
	require.NoError(t, store.UpdatePipeline(pipeline))

	stale.Errors = append(stale.Errors, &errorTypes.PipelineError{
		Type:      errorTypes.PipelineErrorTypeGeneric,
		Message:   "the forge refused the commit status",
		IsWarning: true,
	})
	require.NoError(t, store.UpdatePipelineErrors(&stale))

	got, err := store.GetPipeline(pipeline.ID)
	require.NoError(t, err)
	require.Len(t, got.Errors, 1)
	assert.Equal(t, "the forge refused the commit status", got.Errors[0].Message)
	assert.True(t, got.Errors[0].IsWarning)
	assert.Equal(t, model.StatusSuccess, got.Status, "only the errors may be written")
	assert.EqualValues(t, 1700000000, got.Finished, "only the errors may be written")
	assert.Equal(t, stale.Updated, got.Updated, "the caller's copy and the row agree on the time of the update")
}

func TestPipelineIncrement(t *testing.T) {
	store, closer := newTestStore(t, new(model.Pipeline), new(model.Repo))
	defer closer()

	assert.NoError(t, store.CreateRepo(&model.Repo{ID: 1, Owner: "1", Name: "1", FullName: "1/1"}))
	assert.NoError(t, store.CreateRepo(&model.Repo{ID: 2, Owner: "2", Name: "2", FullName: "2/2"}))

	pipelineA := &model.Pipeline{RepoID: 1}
	if !assert.NoError(t, store.CreatePipeline(pipelineA)) {
		return
	}
	assert.EqualValues(t, 1, pipelineA.Number)

	pipelineB := &model.Pipeline{RepoID: 1}
	assert.NoError(t, store.CreatePipeline(pipelineB))
	assert.EqualValues(t, 2, pipelineB.Number)

	pipelineC := &model.Pipeline{RepoID: 2}
	assert.NoError(t, store.CreatePipeline(pipelineC))
	assert.EqualValues(t, 1, pipelineC.Number)
}

func TestDeletePipeline(t *testing.T) {
	store, closer := newTestStore(t, new(model.Pipeline), new(model.Repo), new(model.Workflow),
		new(model.Step), new(model.LogEntry), new(model.PipelineConfig), new(model.Config), new(model.Task))
	defer closer()

	ctx := context.Background()
	pipelines := []*model.Pipeline{
		{ID: 2, Number: 2, RepoID: 7},
		{ID: 5, Number: 3, RepoID: 7},
		{ID: 8, Number: 4, RepoID: 7},
	}
	_, err := store.db.NewInsert().Model(&pipelines).Exec(ctx)
	assert.NoError(t, err)
	configs := []*model.Config{
		{ID: 23, Hash: "1234", Name: "test", RepoID: 7},
		{ID: 25, Hash: "6789", Name: "test", RepoID: 7},
	}
	_, err = store.db.NewInsert().Model(&configs).Exec(ctx)
	assert.NoError(t, err)
	pipelineConfigs := []*model.PipelineConfig{
		{PipelineID: 2, ConfigID: 23},
		{PipelineID: 5, ConfigID: 23},
		{PipelineID: 8, ConfigID: 25},
	}
	_, err = store.db.NewInsert().Model(&pipelineConfigs).Exec(ctx)
	assert.NoError(t, err)
	tasks := []*model.Task{
		{ID: "task-1", PipelineID: 2, RepoID: 7},
		{ID: "task-2", PipelineID: 8, RepoID: 7},
		{ID: "task-3", PipelineID: 5, RepoID: 7},
	}
	_, err = store.db.NewInsert().Model(&tasks).Exec(ctx)
	assert.NoError(t, err)

	// delete non existing pipeline
	assert.ErrorIs(t, types.RecordNotExist, store.DeletePipeline(&model.Pipeline{ID: 1}))

	// delete pipeline with shares config
	assert.NoError(t, store.DeletePipeline(&model.Pipeline{ID: 2}))
	count, err := store.db.NewSelect().Model((*model.Config)(nil)).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 2, count)

	// verify task for pipeline 2 was deleted
	taskCount, err := store.db.NewSelect().Model((*model.Task)(nil)).Where("pipeline_id = ?", 2).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 0, taskCount, "tasks for deleted pipeline should be removed")

	// verify tasks for other pipelines still exist
	taskCount, err = store.db.NewSelect().Model((*model.Task)(nil)).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 2, taskCount, "tasks for other pipelines should remain")

	// delete pipeline with unique config
	assert.NoError(t, store.DeletePipeline(&model.Pipeline{ID: 8}))
	count, err = store.db.NewSelect().Model((*model.Config)(nil)).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 1, count)

	// verify task for pipeline 8 was also deleted
	taskCount, err = store.db.NewSelect().Model((*model.Task)(nil)).Where("pipeline_id = ?", 8).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 0, taskCount, "tasks for deleted pipeline should be removed")

	// verify only task for pipeline 5 remains
	taskCount, err = store.db.NewSelect().Model((*model.Task)(nil)).Count(context.Background())
	assert.NoError(t, err)
	assert.EqualValues(t, 1, taskCount, "only task for remaining pipeline should exist")
}
