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
		"empty name":         {func(w *NotifyWebhook) { w.Name = " " }, ErrNotifyWebhookName},
		"relative url":       {func(w *NotifyWebhook) { w.URL = "/hook" }, ErrNotifyWebhookURL},
		"other scheme":       {func(w *NotifyWebhook) { w.URL = "file:///etc/passwd" }, ErrNotifyWebhookURL},
		"user info":          {func(w *NotifyWebhook) { w.URL = "https://a:b@example.com" }, ErrNotifyWebhookURL},
		"unknown format":     {func(w *NotifyWebhook) { w.Format = "teams" }, ErrNotifyWebhookFormat},
		"no events":          {func(w *NotifyWebhook) { w.Events = nil }, ErrNotifyWebhookEvents},
		"unknown event":      {func(w *NotifyWebhook) { w.Events = JSONSliceNotificationEvent{"started"} }, ErrNotifyWebhookEvents},
		"pull request":       {func(w *NotifyWebhook) { w.TriggerEvent = EventPull }, ErrNotifyWebhookTrigger},
		"target without one": {func(w *NotifyWebhook) { w.Target = "main" }, ErrNotifyWebhookTarget},
		"target on tag":      {func(w *NotifyWebhook) { w.TriggerEvent, w.Target = EventTag, "v1" }, ErrNotifyWebhookTarget},
	} {
		t.Run(name, func(t *testing.T) {
			w := validNotifyWebhook()
			tc.change(w)
			assert.ErrorIs(t, w.Validate(), tc.err)
		})
	}

	w = validNotifyWebhook()
	w.TriggerEvent, w.Target = EventDeploy, "production"
	assert.NoError(t, w.Validate())
}

func TestNotifyWebhookMatches(t *testing.T) {
	w := &NotifyWebhook{Enabled: true}
	assert.True(t, w.Matches(EventPush, "main"))
	assert.True(t, w.Matches(EventTag, ""))

	w.TriggerEvent = EventPush
	assert.True(t, w.Matches(EventPush, "dev"))
	assert.False(t, w.Matches(EventCron, "nightly"))

	w.Target = "main"
	assert.True(t, w.Matches(EventPush, "main"))
	assert.False(t, w.Matches(EventPush, "dev"))

	w.Enabled = false
	assert.False(t, w.Matches(EventPush, "main"))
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
