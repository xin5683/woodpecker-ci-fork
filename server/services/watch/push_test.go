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

package watch

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server/model"
	smocks "codefloe.com/crowci/crow/v7/server/services/mocks"
)

type pushCall struct {
	pipeline int64
	users    []int64
}

type fakePush struct{ calls []pushCall }

func (f *fakePush) PipelineFailed(_ *model.Repo, p *model.Pipeline, users []int64) {
	f.calls = append(f.calls, pushCall{pipeline: p.Number, users: users})
}

func inAppWatch(id, userID int64) *model.PipelineWatch {
	return &model.PipelineWatch{ID: id, UserID: userID, RepoID: 1, Event: model.EventPush, Target: "main", InApp: true}
}

func TestPipelineFinished_PushesFailureToWatchersWithAccess(t *testing.T) {
	st := smocks.NewMockStore(t)
	private := &model.Repo{ID: 1, FullName: "o/r", Visibility: model.VisibilityPrivate}
	reader := &model.User{ID: 1}
	outsider := &model.User{ID: 2}
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return([]*model.PipelineWatch{
		inAppWatch(1, 1), inAppWatch(2, 2), emailWatch(3, 3, model.NotificationEventSuccess),
	}, nil)
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return(nil, nil)
	st.EXPECT().WatchStateReplace(int64(1), model.EventPush, "main", mock.Anything).Return(nil)
	st.EXPECT().GetUser(int64(1)).Return(reader, nil)
	st.EXPECT().GetUser(int64(2)).Return(outsider, nil)
	st.EXPECT().GetUser(int64(3)).Return(&model.User{ID: 3, Admin: true}, nil)
	st.EXPECT().PermFind(reader, private).Return(&model.Perm{Pull: true}, nil)
	st.EXPECT().PermFind(outsider, private).Return(&model.Perm{}, nil)

	p := &fakePush{}
	svc := NewService(st, nil, "https://ci", "secret", WithPush(p))
	assert.NoError(t, svc.PipelineFinished(t.Context(), private, finishedPipeline(7, model.StatusFailure, wf("a", model.StatusFailure))))
	assert.Equal(t, []pushCall{{pipeline: 7, users: []int64{1, 3}}}, p.calls)
}

func TestPipelineFinished_PushesFailureOncePerPipeline(t *testing.T) {
	st := smocks.NewMockStore(t)
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return([]*model.PipelineWatch{inAppWatch(1, 1)}, nil)
	st.EXPECT().GetUser(int64(1)).Return(&model.User{ID: 1}, nil).Once()
	pl := finishedPipeline(7, model.StatusFailure, wf("a", model.StatusFailure))
	// The second report of the same result finds it stored already.
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return(nil, nil).Once()
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return([]*model.WatchWorkflowState{
		{WorkflowName: "a", Failing: true, PipelineID: pl.ID, PipelineNumber: pl.Number},
	}, nil).Once()
	st.EXPECT().WatchStateReplace(int64(1), model.EventPush, "main", mock.Anything).Return(nil).Once()

	p := &fakePush{}
	svc := NewService(st, nil, "https://ci", "secret", WithPush(p))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, pl))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, pl))
	assert.Len(t, p.calls, 1)
}

func TestPipelineFinished_NoPushOnSuccess(t *testing.T) {
	st := smocks.NewMockStore(t)
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return([]*model.PipelineWatch{inAppWatch(1, 1)}, nil)
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return([]*model.WatchWorkflowState{state("a", true, 1)}, nil)
	st.EXPECT().WatchStateReplace(int64(1), model.EventPush, "main", mock.Anything).Return(nil)

	p := &fakePush{}
	svc := NewService(st, nil, "https://ci", "secret", WithPush(p))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, finishedPipeline(2, model.StatusSuccess, wf("a", model.StatusSuccess))))
	assert.Empty(t, p.calls)
}
