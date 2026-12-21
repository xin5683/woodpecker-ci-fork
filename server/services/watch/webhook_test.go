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
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"codefloe.com/crowci/crow/v7/server/model"
	smocks "codefloe.com/crowci/crow/v7/server/services/mocks"
	"codefloe.com/crowci/crow/v7/server/services/notifywebhook"
)

type sent struct {
	hookID int64
	label  string
}

type fakeSender struct {
	mu     sync.Mutex
	sent   []sent
	status int
	err    error
}

func (f *fakeSender) Send(_ context.Context, hook *model.NotifyWebhook, msg *notifywebhook.Message) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sent{hookID: hook.ID, label: msg.Label})
	return f.status, f.err
}

func hook(id int64, trigger model.WebhookEvent, target string, events ...model.NotificationEvent) *model.NotifyWebhook {
	var triggers model.JSONSliceWebhookEvent
	if trigger != "" {
		triggers = model.JSONSliceWebhookEvent{trigger}
	}
	return &model.NotifyWebhook{ID: id, RepoID: 1, Enabled: true, TriggerEvents: triggers, Target: target, Events: events}
}

func TestPipelineFinished_WebhookWithoutWatches(t *testing.T) {
	st := smocks.NewMockStore(t)
	sender := &fakeSender{status: 204}
	disabled := hook(4, "", "", model.NotificationEventFailure)
	disabled.Enabled = false
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return(nil, nil)
	st.EXPECT().NotifyWebhookListForRepo(svcRepo).Return([]*model.NotifyWebhook{
		hook(1, "", "", model.NotificationEventFailure),
		hook(2, model.EventPush, "main", model.NotificationEventStatusChange),
		hook(3, model.EventPush, "dev", model.NotificationEventFailure),
		disabled,
		hook(5, model.EventCron, "", model.NotificationEventFailure),
		hook(6, "", "", model.NotificationEventSuccess),
	}, nil)
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return(nil, nil)
	st.EXPECT().WatchStateReplace(int64(1), model.EventPush, "main", mock.Anything).Return(nil)
	st.EXPECT().NotifyWebhookSetDelivery(int64(1), mock.Anything, 204, "").Return(nil).Once()
	st.EXPECT().NotifyWebhookSetDelivery(int64(2), mock.Anything, 204, "").Return(nil).Once()

	svc := NewService(st, nil, "https://ci", "secret", WithWebhooks(sender))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, finishedPipeline(1, model.StatusFailure, wf("a", model.StatusFailure))))
	assert.Equal(t, []sent{{1, notifywebhook.LabelBroken}, {2, notifywebhook.LabelBroken}}, sender.sent)
}

func TestPipelineFinished_WebhookFixedAndDeliveryError(t *testing.T) {
	st := smocks.NewMockStore(t)
	sender := &fakeSender{status: 500, err: errors.New("the webhook answered 500")}
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return(nil, nil)
	st.EXPECT().NotifyWebhookListForRepo(svcRepo).Return([]*model.NotifyWebhook{
		hook(1, "", "", model.NotificationEventStatusChange),
		hook(2, "", "", model.NotificationEventFailure),
	}, nil)
	st.EXPECT().WatchStateList(int64(1), model.EventPush, "main").Return([]*model.WatchWorkflowState{state("a", true, 1)}, nil)
	st.EXPECT().WatchStateReplace(int64(1), model.EventPush, "main", mock.Anything).Return(nil)
	st.EXPECT().NotifyWebhookSetDelivery(int64(1), mock.Anything, 500, "the webhook answered 500").Return(nil).Once()

	svc := NewService(st, nil, "https://ci", "secret", WithWebhooks(sender))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, finishedPipeline(2, model.StatusSuccess, wf("a", model.StatusSuccess))))
	assert.Equal(t, []sent{{1, notifywebhook.LabelFixed}}, sender.sent)
}

func TestPipelineFinished_NoWebhooksNoWatchesNoWrites(t *testing.T) {
	st := smocks.NewMockStore(t)
	st.EXPECT().WatchListByKey(int64(1), model.EventPush, "main").Return(nil, nil)
	st.EXPECT().NotifyWebhookListForRepo(svcRepo).Return([]*model.NotifyWebhook{hook(1, model.EventPush, "dev", model.NotificationEventFailure)}, nil)
	svc := NewService(st, nil, "https://ci", "secret", WithWebhooks(&fakeSender{}))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, finishedPipeline(1, model.StatusFailure, wf("a", model.StatusFailure))))
}

func pullPipeline(status model.StatusValue) *model.Pipeline {
	p := finishedPipeline(3, status, wf("a", status))
	p.Event, p.Ref, p.Title = model.EventPull, "refs/pull/9/head", "Update dependency"
	return p
}

func TestPipelineFinished_PullRequestWebhooks(t *testing.T) {
	st := smocks.NewMockStore(t)
	sender := &fakeSender{status: 204}
	st.EXPECT().NotifyWebhookListForRepo(svcRepo).Return([]*model.NotifyWebhook{
		hook(1, "", "", model.NotificationEventFailure),
		hook(2, model.EventPull, "", model.NotificationEventFailure),
		hook(3, model.EventPull, "main", model.NotificationEventSuccess),
		hook(4, model.EventPull, "dev", model.NotificationEventFailure),
		hook(5, model.EventPull, "main", model.NotificationEventFailure),
	}, nil)
	st.EXPECT().NotifyWebhookClaimSend(int64(2), "300:failure").Return(true, nil).Once()
	st.EXPECT().NotifyWebhookClaimSend(int64(5), "300:failure").Return(false, nil).Once()
	st.EXPECT().NotifyWebhookSetDelivery(int64(2), mock.Anything, 204, "").Return(nil).Once()

	svc := NewService(st, nil, "https://ci", "secret", WithWebhooks(sender))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, pullPipeline(model.StatusFailure)))
	assert.Equal(t, []sent{{2, string(model.StatusFailure)}}, sender.sent, "webhook 5 had sent this outcome already")
}

func TestPipelineFinished_PullRequestKeepsNoState(t *testing.T) {
	st := smocks.NewMockStore(t)
	sender := &fakeSender{status: 204}
	st.EXPECT().NotifyWebhookListForRepo(svcRepo).Return([]*model.NotifyWebhook{
		hook(1, model.EventPull, "", model.NotificationEventSuccess),
	}, nil)
	st.EXPECT().NotifyWebhookClaimSend(int64(1), "300:success").Return(true, nil).Once()
	st.EXPECT().NotifyWebhookSetDelivery(int64(1), mock.Anything, 204, "").Return(nil).Once()

	svc := NewService(st, nil, "https://ci", "secret", WithWebhooks(sender))
	assert.NoError(t, svc.PipelineFinished(t.Context(), svcRepo, pullPipeline(model.StatusSuccess)))
	assert.Equal(t, []sent{{1, string(model.StatusSuccess)}}, sender.sent)
}
