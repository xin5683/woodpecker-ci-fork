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
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/uptrace/bun"
)

// NotifyWebhookFormat decides the body sent to a notification webhook.
type NotifyWebhookFormat string

const (
	// NotifyWebhookFormatCrow is Crow's own versioned JSON, signed with HMAC.
	NotifyWebhookFormatCrow NotifyWebhookFormat = "crow"
	// NotifyWebhookFormatDiscord is a Discord webhook message.
	NotifyWebhookFormatDiscord NotifyWebhookFormat = "discord"
	// NotifyWebhookFormatSlack is a Slack incoming webhook message, which
	// Mattermost and Rocket.Chat accept as well.
	NotifyWebhookFormatSlack NotifyWebhookFormat = "slack"
	// NotifyWebhookFormatNtfy is a plain text ntfy message.
	NotifyWebhookFormatNtfy NotifyWebhookFormat = "ntfy"
	// NotifyWebhookFormatGotify is a Gotify message.
	NotifyWebhookFormatGotify NotifyWebhookFormat = "gotify"
)

// NotifyWebhookFormats lists the supported formats.
var NotifyWebhookFormats = []NotifyWebhookFormat{
	NotifyWebhookFormatCrow,
	NotifyWebhookFormatDiscord,
	NotifyWebhookFormatSlack,
	NotifyWebhookFormatNtfy,
	NotifyWebhookFormatGotify,
}

const (
	notifyWebhookNameMaxLen   = 255
	notifyWebhookURLMaxLen    = 2048
	notifyWebhookTargetMaxLen = 255
	notifyWebhookErrorMaxLen  = 500
)

var (
	ErrNotifyWebhookName    = errors.New("the name must be between 1 and 255 characters")
	ErrNotifyWebhookURL     = errors.New("the URL must be an absolute http or https URL without user info")
	ErrNotifyWebhookFormat  = errors.New("unknown format")
	ErrNotifyWebhookEvents  = errors.New("select at least one event: success, failure or status_change")
	ErrNotifyWebhookTrigger = errors.New("the triggers must be push, pull request, manual, cron, deployment, tag or release")
	ErrNotifyWebhookTarget  = errors.New("a target needs triggers that share its meaning: a branch for push, pull request and manual, " +
		"a cron name for cron alone, or an environment for deployment alone")
	ErrNotifyWebhookPull = errors.New("pull request webhooks send failures and successes, not status changes")
)

// NotifyWebhook posts pipeline outcomes of a repository, or of every
// repository of an organization, to an external service.
type NotifyWebhook struct {
	bun.BaseModel `bun:"table:notify_webhooks"`

	ID     int64  `json:"id"      bun:"id,pk,autoincrement"`
	OrgID  int64  `json:"org_id"  bun:"org_id,notnull,default:0"`
	RepoID int64  `json:"repo_id" bun:"repo_id,notnull,default:0"`
	Name   string `json:"name"    bun:"name,type:varchar(255),notnull"`
	// URL is the credential of most chat webhooks, so it is stored encrypted
	// and never sent to clients; Host shows where it points.
	URL  string `json:"-"    bun:"url,type:text,notnull"`
	Host string `json:"host" bun:"host,type:varchar(255),notnull"`
	// Secret signs the body of the crow format; it is never sent to clients.
	Secret    string              `json:"-"          bun:"secret,type:text"`
	HasSecret bool                `json:"has_secret" bun:"-"`
	Format    NotifyWebhookFormat `json:"format"     bun:"format,type:varchar(20),notnull"`
	// Events are the outcomes that are sent.
	Events JSONSliceNotificationEvent `json:"events" bun:"events,type:text"`
	// TriggerEvents limits the webhook to pipelines of these events; empty
	// allows every event that can be watched. Pull requests are only sent when
	// listed here, so a webhook for all events does not post every pull request.
	TriggerEvents JSONSliceWebhookEvent `json:"trigger_events" bun:"trigger_events,type:text"`
	// Target narrows the triggers to a branch, the target branch of a pull
	// request, a cron name or an environment; empty matches any.
	Target  string `json:"target"  bun:"target,type:varchar(255),notnull"`
	Enabled bool   `json:"enabled" bun:"enabled,notnull"`
	// LastDelivery, LastStatus and LastError describe the latest attempt;
	// LastStatus is the HTTP status, or 0 when no response arrived.
	LastDelivery int64  `json:"last_delivery" bun:"last_delivery,notnull,default:0"`
	LastStatus   int    `json:"last_status"   bun:"last_status,notnull,default:0"`
	LastError    string `json:"last_error"    bun:"last_error,type:varchar(500),notnull"`
	// LastSent is the pipeline outcome sent last, which keeps a pull request
	// pipeline that is reported finished twice from being sent twice.
	LastSent string `json:"-"             bun:"last_sent,type:varchar(64),notnull,default:''"`
	Created  int64  `json:"created"       bun:"created,notnull,default:0"`
	Updated  int64  `json:"updated"       bun:"updated,notnull,default:0"`
} //	@name	NotifyWebhook

// IsOrganization reports whether the webhook covers all repos of an org.
func (w *NotifyWebhook) IsOrganization() bool {
	return w.RepoID == 0 && w.OrgID != 0
}

// SetURL stores the URL together with the host shown to clients.
func (w *NotifyWebhook) SetURL(raw string) error {
	u, err := ParseNotifyWebhookURL(raw)
	if err != nil {
		return err
	}
	w.URL = raw
	w.Host = u.Host
	return nil
}

// ParseNotifyWebhookURL parses an absolute http or https URL without user info.
func ParseNotifyWebhookURL(raw string) (*url.URL, error) {
	if raw == "" || len(raw) > notifyWebhookURLMaxLen {
		return nil, ErrNotifyWebhookURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, ErrNotifyWebhookURL
	}
	return u, nil
}

// SetDeliveryError stores a delivery error, cut to fit its column.
func (w *NotifyWebhook) SetDeliveryError(msg string) {
	w.LastError = TruncateNotifyWebhookError(msg)
}

// TruncateNotifyWebhookError cuts a delivery error to fit its column.
func TruncateNotifyWebhookError(msg string) string {
	if len(msg) <= notifyWebhookErrorMaxLen {
		return msg
	}
	return strings.ToValidUTF8(msg[:notifyWebhookErrorMaxLen], "")
}

// Validate checks the settings of a webhook and removes duplicate events.
func (w *NotifyWebhook) Validate() error {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" || len(w.Name) > notifyWebhookNameMaxLen {
		return ErrNotifyWebhookName
	}
	if _, err := ParseNotifyWebhookURL(w.URL); err != nil {
		return err
	}
	if !slices.Contains(NotifyWebhookFormats, w.Format) {
		return fmt.Errorf("%w %q", ErrNotifyWebhookFormat, w.Format)
	}

	events := make(JSONSliceNotificationEvent, 0, len(w.Events))
	for _, e := range w.Events {
		switch e {
		case NotificationEventSuccess, NotificationEventFailure, NotificationEventStatusChange:
		default:
			return ErrNotifyWebhookEvents
		}
		if !slices.Contains(events, e) {
			events = append(events, e)
		}
	}
	if len(events) == 0 {
		return ErrNotifyWebhookEvents
	}
	w.Events = events

	triggers := make(JSONSliceWebhookEvent, 0, len(w.TriggerEvents))
	for _, e := range w.TriggerEvents {
		if e != EventPull && !IsWatchableEvent(e) {
			return ErrNotifyWebhookTrigger
		}
		if !slices.Contains(triggers, e) {
			triggers = append(triggers, e)
		}
	}
	w.TriggerEvents = triggers
	if slices.Equal(triggers, JSONSliceWebhookEvent{EventPull}) && slices.Contains(w.Events, NotificationEventStatusChange) {
		return ErrNotifyWebhookPull
	}

	w.Target = strings.TrimSpace(w.Target)
	if len(w.Target) > notifyWebhookTargetMaxLen {
		return ErrNotifyWebhookTarget
	}
	if w.Target != "" && !sharedTarget(triggers) {
		return ErrNotifyWebhookTarget
	}
	return nil
}

// sharedTarget reports whether a target means the same for every trigger.
func sharedTarget(triggers []WebhookEvent) bool {
	if len(triggers) == 0 {
		return false
	}
	kind := notifyWebhookTargetKind(triggers[0])
	for _, e := range triggers[1:] {
		if notifyWebhookTargetKind(e) != kind {
			return false
		}
	}
	return kind != ""
}

// notifyWebhookTargetKind is what a target matches for an event, or empty
// when the event takes no target.
func notifyWebhookTargetKind(e WebhookEvent) string {
	switch e {
	case EventPush, EventPull, EventManual:
		return "branch"
	case EventCron:
		return "cron"
	case EventDeploy:
		return "environment"
	default:
		return ""
	}
}

// Matches reports whether the webhook covers a pipeline with the watch key,
// or a pull request pipeline into the target branch.
func (w *NotifyWebhook) Matches(event WebhookEvent, target string) bool {
	if !w.Enabled {
		return false
	}
	if !slices.Contains(w.TriggerEvents, event) && (event == EventPull || len(w.TriggerEvents) != 0) {
		return false
	}
	return w.Target == "" || w.Target == target
}

// Wants reports whether the webhook sends an outcome: whether the run
// failed or succeeded, and whether the state of the run's key flipped.
func (w *NotifyWebhook) Wants(runFailing, runSuccess, flipped bool) bool {
	return (slices.Contains(w.Events, NotificationEventFailure) && runFailing) ||
		(slices.Contains(w.Events, NotificationEventSuccess) && runSuccess) ||
		(slices.Contains(w.Events, NotificationEventStatusChange) && flipped)
}

// Redacted returns a copy that is safe to send to clients.
func (w *NotifyWebhook) Redacted() *NotifyWebhook {
	c := *w
	c.HasSecret = w.Secret != ""
	c.URL = ""
	c.Secret = ""
	return &c
}
