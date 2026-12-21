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

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validNotifyWebhook() *NotifyWebhook {
	return &NotifyWebhook{
		Name:   " ci ",
		URL:    "https://discord.com/api/webhooks/1/token",
		Format: NotifyWebhookFormatDiscord,
		Events: JSONSliceNotificationEvent{NotificationEventFailure, NotificationEventFailure},
	}
}

func TestNotifyWebhookValidate(t *testing.T) {
	w := validNotifyWebhook()
	require.NoError(t, w.Validate())
	assert.Equal(t, "ci", w.Name)
	assert.Equal(t, JSONSliceNotificationEvent{NotificationEventFailure}, w.Events, "duplicates are removed")

	for name, tc := range map[string]struct {
		change func(*NotifyWebhook)
		err    error
	}{
		"empty name":          {func(w *NotifyWebhook) { w.Name = " " }, ErrNotifyWebhookName},
		"relative url":        {func(w *NotifyWebhook) { w.URL = "/hook" }, ErrNotifyWebhookURL},
		"other scheme":        {func(w *NotifyWebhook) { w.URL = "file:///etc/passwd" }, ErrNotifyWebhookURL},
		"user info":           {func(w *NotifyWebhook) { w.URL = "https://a:b@example.com" }, ErrNotifyWebhookURL},
		"unknown format":      {func(w *NotifyWebhook) { w.Format = "teams" }, ErrNotifyWebhookFormat},
		"no events":           {func(w *NotifyWebhook) { w.Events = nil }, ErrNotifyWebhookEvents},
		"unknown event":       {func(w *NotifyWebhook) { w.Events = JSONSliceNotificationEvent{"started"} }, ErrNotifyWebhookEvents},
		"closed pull request": {func(w *NotifyWebhook) { w.TriggerEvents = JSONSliceWebhookEvent{EventPush, EventPullClosed} }, ErrNotifyWebhookTrigger},
		"pull request change": {func(w *NotifyWebhook) {
			w.TriggerEvents, w.Events = JSONSliceWebhookEvent{EventPull, EventPull}, JSONSliceNotificationEvent{NotificationEventFailure, NotificationEventStatusChange}
		}, ErrNotifyWebhookPull},
		"target without one": {func(w *NotifyWebhook) { w.Target = "main" }, ErrNotifyWebhookTarget},
		"target on tag":      {func(w *NotifyWebhook) { w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventTag}, "v1" }, ErrNotifyWebhookTarget},
		"branch and tag": {func(w *NotifyWebhook) {
			w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventPush, EventTag}, "main"
		}, ErrNotifyWebhookTarget},
		"cron with push": {func(w *NotifyWebhook) {
			w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventCron, EventPush}, "nightly"
		}, ErrNotifyWebhookTarget},
	} {
		t.Run(name, func(t *testing.T) {
			w := validNotifyWebhook()
			tc.change(w)
			assert.ErrorIs(t, w.Validate(), tc.err)
		})
	}

	w = validNotifyWebhook()
	w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventDeploy}, "production"
	assert.NoError(t, w.Validate())

	w = validNotifyWebhook()
	w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventPush, EventPull, EventManual, EventPull}, "main"
	w.Events = JSONSliceNotificationEvent{NotificationEventFailure, NotificationEventSuccess}
	assert.NoError(t, w.Validate())
	assert.Equal(t, JSONSliceWebhookEvent{EventPush, EventPull, EventManual}, w.TriggerEvents, "duplicates are removed")

	// status changes of a mixed webhook cover its other events
	w = validNotifyWebhook()
	w.TriggerEvents = JSONSliceWebhookEvent{EventPush, EventTag, EventPull}
	w.Events = JSONSliceNotificationEvent{NotificationEventStatusChange}
	assert.NoError(t, w.Validate())
}

func TestNotifyWebhookMatches(t *testing.T) {
	w := &NotifyWebhook{Enabled: true}
	assert.True(t, w.Matches(EventPush, "main"))
	assert.True(t, w.Matches(EventTag, ""))

	w.TriggerEvents = JSONSliceWebhookEvent{EventPush}
	assert.True(t, w.Matches(EventPush, "dev"))
	assert.False(t, w.Matches(EventCron, "nightly"))

	w.Target = "main"
	assert.True(t, w.Matches(EventPush, "main"))
	assert.False(t, w.Matches(EventPush, "dev"))

	w.Enabled = false
	assert.False(t, w.Matches(EventPush, "main"))
}

func TestNotifyWebhookMatchesPullRequests(t *testing.T) {
	w := &NotifyWebhook{Enabled: true}
	assert.False(t, w.Matches(EventPull, "main"), "a webhook for all events leaves out pull requests")

	w.TriggerEvents = JSONSliceWebhookEvent{EventPull}
	assert.True(t, w.Matches(EventPull, "dev"))
	assert.False(t, w.Matches(EventPush, "dev"))

	w.Target = "main"
	assert.True(t, w.Matches(EventPull, "main"))
	assert.False(t, w.Matches(EventPull, "dev"))
	w.TriggerEvents, w.Target = JSONSliceWebhookEvent{EventPush, EventTag, EventPull}, ""
	assert.True(t, w.Matches(EventPush, "dev"))
	assert.True(t, w.Matches(EventTag, ""))
	assert.True(t, w.Matches(EventPull, "dev"))
	assert.False(t, w.Matches(EventCron, "nightly"))
}

func TestNotifyWebhookRedacted(t *testing.T) {
	w := validNotifyWebhook()
	w.Secret = "s"
	require.NoError(t, w.SetURL(w.URL))
	r := w.Redacted()
	assert.Empty(t, r.URL)
	assert.Empty(t, r.Secret)
	assert.True(t, r.HasSecret)
	assert.Equal(t, "discord.com", r.Host)
	assert.NotEmpty(t, w.URL, "the original keeps its URL")
}
