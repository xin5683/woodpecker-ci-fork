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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
)

func TestNotifyWebhookCRUD(t *testing.T) {
	store, closer := newTestStore(t, new(model.NotifyWebhook))
	defer closer()

	repoHook := &model.NotifyWebhook{
		RepoID: 2, Name: "repo", URL: "https://discord.com/api/webhooks/1/x", Host: "discord.com",
		Format: model.NotifyWebhookFormatDiscord, Events: model.JSONSliceNotificationEvent{model.NotificationEventFailure},
		TriggerEvents: model.JSONSliceWebhookEvent{model.EventPush, model.EventPull}, Target: "main", Enabled: true,
	}
	require.NoError(t, store.NotifyWebhookCreate(repoHook))
	assert.NotZero(t, repoHook.ID)
	assert.NotZero(t, repoHook.Created)

	orgHook := &model.NotifyWebhook{
		OrgID: 1, Name: "org", URL: "https://hooks.slack.com/x", Host: "hooks.slack.com",
		Format: model.NotifyWebhookFormatSlack, Events: model.JSONSliceNotificationEvent{model.NotificationEventStatusChange},
	}
	require.NoError(t, store.NotifyWebhookCreate(orgHook))
	otherRepo := &model.NotifyWebhook{
		RepoID: 3, Name: "other", URL: "https://example.com", Host: "example.com", Format: model.NotifyWebhookFormatCrow,
	}
	require.NoError(t, store.NotifyWebhookCreate(otherRepo))

	got, err := store.NotifyWebhookGet(repoHook.ID)
	require.NoError(t, err)
	assert.Equal(t, "https://discord.com/api/webhooks/1/x", got.URL)
	assert.Equal(t, model.JSONSliceNotificationEvent{model.NotificationEventFailure}, got.Events)
	assert.True(t, got.Enabled)

	list, err := store.NotifyWebhookListRepo(2)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	list, err = store.NotifyWebhookListOrg(1)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, orgHook.ID, list[0].ID)

	list, err = store.NotifyWebhookListForRepo(&model.Repo{ID: 2, OrgID: 1})
	require.NoError(t, err)
	assert.Len(t, list, 2, "the repo's own webhook and its org's")

	list, err = store.NotifyWebhookListForRepo(&model.Repo{ID: 3})
	require.NoError(t, err)
	assert.Len(t, list, 1)

	require.NoError(t, store.NotifyWebhookSetDelivery(repoHook.ID, 1234, 404, strings.Repeat("x", 600)))
	got, err = store.NotifyWebhookGet(repoHook.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1234), got.LastDelivery)
	assert.Equal(t, 404, got.LastStatus)
	assert.Len(t, got.LastError, 500)
	assert.Equal(t, "https://discord.com/api/webhooks/1/x", got.URL, "recording a delivery keeps the URL")

	claimed, err := store.NotifyWebhookClaimSend(repoHook.ID, "300:failure")
	require.NoError(t, err)
	assert.True(t, claimed)
	claimed, err = store.NotifyWebhookClaimSend(repoHook.ID, "300:failure")
	require.NoError(t, err)
	assert.False(t, claimed, "an outcome is claimed once")
	claimed, err = store.NotifyWebhookClaimSend(orgHook.ID, "300:failure")
	require.NoError(t, err)
	assert.True(t, claimed, "each webhook claims on its own")
	claimed, err = store.NotifyWebhookClaimSend(repoHook.ID, "300:success")
	require.NoError(t, err)
	assert.True(t, claimed)

	got, err = store.NotifyWebhookGet(repoHook.ID)
	require.NoError(t, err)
	got.Enabled = false
	require.NoError(t, store.NotifyWebhookUpdate(got))
	got, err = store.NotifyWebhookGet(repoHook.ID)
	require.NoError(t, err)
	assert.False(t, got.Enabled)

	all, err := store.NotifyWebhookListAll()
	require.NoError(t, err)
	assert.Len(t, all, 3)

	require.NoError(t, store.NotifyWebhookDelete(repoHook.ID))
	_, err = store.NotifyWebhookGet(repoHook.ID)
	assert.ErrorIs(t, err, types.RecordNotExist)
	assert.ErrorIs(t, store.NotifyWebhookDelete(repoHook.ID), types.RecordNotExist)
}
