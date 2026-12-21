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

package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/services/notifywebhook"
	"codefloe.com/crowci/crow/v7/server/store"
)

// testWebhookTimeout bounds a test delivery, which the caller waits for.
const testWebhookTimeout = 30 * time.Second

// NotifyWebhookBody creates a notification webhook.
type NotifyWebhookBody struct {
	Name          string                    `json:"name" minLength:"1" maxLength:"255" doc:"a name to recognize the webhook by"`
	URL           string                    `json:"url" minLength:"1" maxLength:"2048" doc:"the http or https URL to post to; it is stored encrypted and never returned"`
	Secret        string                    `json:"secret,omitempty" maxLength:"255" doc:"signs the body of the crow format with HMAC-SHA256; never returned"`
	Format        model.NotifyWebhookFormat `json:"format" enum:"crow,discord,slack,ntfy,gotify" doc:"the body to send"`
	Events        []model.NotificationEvent `json:"events" doc:"outcomes to send: success, failure, status_change"`
	TriggerEvents []model.WebhookEvent      `json:"trigger_events,omitempty" doc:"only pipelines of these events: push, pull_request, manual, cron, deployment, tag or release; empty for all but pull_request"`
	Target        string                    `json:"target,omitempty" maxLength:"255" doc:"only this branch (push, pull_request, manual), cron name (cron alone) or environment (deployment alone); empty for all"`
	Enabled       *bool                     `json:"enabled,omitempty" doc:"defaults to true"`
}

// NotifyWebhookPatchBody updates a notification webhook; omitted fields are kept.
type NotifyWebhookPatchBody struct {
	Name          *string                    `json:"name,omitempty" maxLength:"255"`
	URL           *string                    `json:"url,omitempty" maxLength:"2048" doc:"replaces the URL"`
	Secret        *string                    `json:"secret,omitempty" maxLength:"255" doc:"replaces the signing secret; empty removes it"`
	Format        *model.NotifyWebhookFormat `json:"format,omitempty" enum:"crow,discord,slack,ntfy,gotify"`
	Events        []model.NotificationEvent  `json:"events,omitempty"`
	TriggerEvents *[]model.WebhookEvent      `json:"trigger_events,omitempty" doc:"an empty list covers all events but pull_request"`
	Target        *string                    `json:"target,omitempty" maxLength:"255" doc:"empty for all targets"`
	Enabled       *bool                      `json:"enabled,omitempty"`
}

// NotifyWebhookTestResult is the outcome of a test delivery.
type NotifyWebhookTestResult struct {
	Status int    `json:"status" doc:"the HTTP status of the response, 0 when none arrived"`
	Error  string `json:"error,omitempty" doc:"why the delivery failed"`
}

type notifyWebhookOwner struct {
	orgID, repoID int64
	// name is shown in a test message in place of a repository name.
	name string
	// link is the page a test message links to.
	link string
}

func repoWebhookOwner(ctx context.Context) notifyWebhookOwner {
	repo := session.Repo(ginCtx(ctx))
	return notifyWebhookOwner{
		repoID: repo.ID,
		name:   repo.FullName,
		link:   fmt.Sprintf("%s/repos/%d", strings.TrimRight(server.Config.Server.Host, "/"), repo.ID),
	}
}

func orgWebhookOwner(ctx context.Context) notifyWebhookOwner {
	org := session.Org(ginCtx(ctx))
	return notifyWebhookOwner{
		orgID: org.ID,
		name:  org.Name,
		link:  fmt.Sprintf("%s/orgs/%d", strings.TrimRight(server.Config.Server.Host, "/"), org.ID),
	}
}

func (o notifyWebhookOwner) owns(w *model.NotifyWebhook) bool {
	return w.OrgID == o.orgID && w.RepoID == o.repoID
}

func (o notifyWebhookOwner) list(s store.Store) ([]*model.NotifyWebhook, error) {
	if o.repoID != 0 {
		return s.NotifyWebhookListRepo(o.repoID)
	}
	return s.NotifyWebhookListOrg(o.orgID)
}

func (o notifyWebhookOwner) find(s store.Store, id int64) (*model.NotifyWebhook, error) {
	w, err := s.NotifyWebhookGet(id)
	if err != nil {
		return nil, dbErr(err)
	}
	if !o.owns(w) {
		return nil, huma.Error404NotFound("not found")
	}
	return w, nil
}

func notifyWebhookSender() (*notifywebhook.Sender, error) {
	sender := server.Config.Services.NotifyWebhooks
	if sender == nil {
		return nil, huma.Error503ServiceUnavailable("notification webhooks are not available")
	}
	return sender, nil
}

// checkNotifyWebhook validates a webhook and whether its URL can be reached.
func checkNotifyWebhook(ctx context.Context, sender *notifywebhook.Sender, w *model.NotifyWebhook, urlChanged bool) error {
	if err := w.Validate(); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	if urlChanged {
		if err := sender.CheckURL(ctx, w.URL); err != nil {
			return huma.Error422UnprocessableEntity(err.Error())
		}
		if err := w.SetURL(w.URL); err != nil {
			return huma.Error422UnprocessableEntity(err.Error())
		}
	}
	return nil
}

func redactNotifyWebhooks(hooks []*model.NotifyWebhook) []*model.NotifyWebhook {
	out := make([]*model.NotifyWebhook, 0, len(hooks))
	for _, w := range hooks {
		out = append(out, w.Redacted())
	}
	return out
}

func listNotifyWebhooks(ctx context.Context, owner notifyWebhookOwner) ([]*model.NotifyWebhook, error) {
	hooks, err := owner.list(store.FromContext(ginCtx(ctx)))
	if err != nil {
		return nil, dbErr(err)
	}
	return redactNotifyWebhooks(hooks), nil
}

func getNotifyWebhook(ctx context.Context, owner notifyWebhookOwner, id int64) (*model.NotifyWebhook, error) {
	w, err := owner.find(store.FromContext(ginCtx(ctx)), id)
	if err != nil {
		return nil, err
	}
	return w.Redacted(), nil
}

func createNotifyWebhook(ctx context.Context, owner notifyWebhookOwner, body *NotifyWebhookBody) (*model.NotifyWebhook, error) {
	sender, err := notifyWebhookSender()
	if err != nil {
		return nil, err
	}
	w := &model.NotifyWebhook{
		OrgID:         owner.orgID,
		RepoID:        owner.repoID,
		Name:          body.Name,
		URL:           strings.TrimSpace(body.URL),
		Secret:        body.Secret,
		Format:        body.Format,
		Events:        body.Events,
		TriggerEvents: body.TriggerEvents,
		Target:        body.Target,
		Enabled:       body.Enabled == nil || *body.Enabled,
	}
	if err := checkNotifyWebhook(ctx, sender, w, true); err != nil {
		return nil, err
	}
	if err := store.FromContext(ginCtx(ctx)).NotifyWebhookCreate(w); err != nil {
		return nil, huma.Error500InternalServerError(fmt.Sprintf("Error creating notification webhook. %s", err))
	}
	return w.Redacted(), nil
}

func patchNotifyWebhook(ctx context.Context, owner notifyWebhookOwner, id int64, body *NotifyWebhookPatchBody) (*model.NotifyWebhook, error) {
	sender, err := notifyWebhookSender()
	if err != nil {
		return nil, err
	}
	_store := store.FromContext(ginCtx(ctx))
	w, err := owner.find(_store, id)
	if err != nil {
		return nil, err
	}
	urlChanged := false
	if body.Name != nil {
		w.Name = *body.Name
	}
	if body.URL != nil {
		w.URL = strings.TrimSpace(*body.URL)
		urlChanged = true
	}
	if body.Secret != nil {
		w.Secret = *body.Secret
	}
	if body.Format != nil {
		w.Format = *body.Format
	}
	if body.Events != nil {
		w.Events = body.Events
	}
	if body.TriggerEvents != nil {
		w.TriggerEvents = *body.TriggerEvents
	}
	if body.Target != nil {
		w.Target = *body.Target
	}
	if body.Enabled != nil {
		w.Enabled = *body.Enabled
	}
	if err := checkNotifyWebhook(ctx, sender, w, urlChanged); err != nil {
		return nil, err
	}
	if urlChanged {
		// the status of the old URL says nothing about the new one
		w.LastDelivery, w.LastStatus, w.LastError = 0, 0, ""
	}
	if err := _store.NotifyWebhookUpdate(w); err != nil {
		return nil, huma.Error500InternalServerError(fmt.Sprintf("Error updating notification webhook. %s", err))
	}
	return w.Redacted(), nil
}

func deleteNotifyWebhook(ctx context.Context, owner notifyWebhookOwner, id int64) error {
	_store := store.FromContext(ginCtx(ctx))
	if _, err := owner.find(_store, id); err != nil {
		return err
	}
	if err := _store.NotifyWebhookDelete(id); err != nil {
		return dbErr(err)
	}
	return nil
}

func testNotifyWebhook(ctx context.Context, owner notifyWebhookOwner, id int64) (*NotifyWebhookTestResult, error) {
	sender, err := notifyWebhookSender()
	if err != nil {
		return nil, err
	}
	_store := store.FromContext(ginCtx(ctx))
	w, err := owner.find(_store, id)
	if err != nil {
		return nil, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, testWebhookTimeout)
	defer cancel()
	msg := &notifywebhook.Message{
		Repo:     &model.Repo{ID: owner.repoID, FullName: owner.name},
		Pipeline: &model.Pipeline{},
		Label:    notifywebhook.LabelTest,
		Link:     owner.link,
	}
	status, sendErr := sender.Send(sendCtx, w, msg)
	result := &NotifyWebhookTestResult{Status: status}
	if sendErr != nil {
		result.Error = sendErr.Error()
	}
	if err := _store.NotifyWebhookSetDelivery(w.ID, time.Now().Unix(), status, result.Error); err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return result, nil
}

type RepoNotifyWebhookListInput struct {
	RepoID int64 `path:"repo_id" doc:"the repository id"`
}

type NotifyWebhookListOutput struct {
	Body []*model.NotifyWebhook
}

type NotifyWebhookOutput struct {
	Body *model.NotifyWebhook
}

type RepoNotifyWebhookInput struct {
	RepoID    int64 `path:"repo_id" doc:"the repository id"`
	WebhookID int64 `path:"webhook_id" doc:"the webhook id"`
}

type PostRepoNotifyWebhookInput struct {
	RepoID int64 `path:"repo_id" doc:"the repository id"`
	Body   NotifyWebhookBody
}

type PatchRepoNotifyWebhookInput struct {
	RepoID    int64 `path:"repo_id" doc:"the repository id"`
	WebhookID int64 `path:"webhook_id" doc:"the webhook id"`
	Body      NotifyWebhookPatchBody
}

type NotifyWebhookTestOutput struct {
	Body *NotifyWebhookTestResult
}

// GetRepoNotifyWebhooks lists the notification webhooks of a repository.
func GetRepoNotifyWebhooks(ctx context.Context, _ *RepoNotifyWebhookListInput) (*NotifyWebhookListOutput, error) {
	hooks, err := listNotifyWebhooks(ctx, repoWebhookOwner(ctx))
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookListOutput{Body: hooks}, nil
}

// GetRepoNotifyWebhook returns a notification webhook of a repository.
func GetRepoNotifyWebhook(ctx context.Context, input *RepoNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := getNotifyWebhook(ctx, repoWebhookOwner(ctx), input.WebhookID)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// PostRepoNotifyWebhook creates a notification webhook of a repository.
func PostRepoNotifyWebhook(ctx context.Context, input *PostRepoNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := createNotifyWebhook(ctx, repoWebhookOwner(ctx), &input.Body)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// PatchRepoNotifyWebhook updates a notification webhook of a repository.
func PatchRepoNotifyWebhook(ctx context.Context, input *PatchRepoNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := patchNotifyWebhook(ctx, repoWebhookOwner(ctx), input.WebhookID, &input.Body)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// DeleteRepoNotifyWebhook deletes a notification webhook of a repository.
func DeleteRepoNotifyWebhook(ctx context.Context, input *RepoNotifyWebhookInput) (*struct{}, error) {
	return nil, deleteNotifyWebhook(ctx, repoWebhookOwner(ctx), input.WebhookID)
}

// PostRepoNotifyWebhookTest sends a test message to a notification webhook of a repository.
func PostRepoNotifyWebhookTest(ctx context.Context, input *RepoNotifyWebhookInput) (*NotifyWebhookTestOutput, error) {
	result, err := testNotifyWebhook(ctx, repoWebhookOwner(ctx), input.WebhookID)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookTestOutput{Body: result}, nil
}

type OrgNotifyWebhookListInput struct {
	OrgID int64 `path:"org_id" doc:"the org's id"`
}

type OrgNotifyWebhookInput struct {
	OrgID     int64 `path:"org_id" doc:"the org's id"`
	WebhookID int64 `path:"webhook_id" doc:"the webhook id"`
}

type PostOrgNotifyWebhookInput struct {
	OrgID int64 `path:"org_id" doc:"the org's id"`
	Body  NotifyWebhookBody
}

type PatchOrgNotifyWebhookInput struct {
	OrgID     int64 `path:"org_id" doc:"the org's id"`
	WebhookID int64 `path:"webhook_id" doc:"the webhook id"`
	Body      NotifyWebhookPatchBody
}

// GetOrgNotifyWebhooks lists the notification webhooks of an organization.
func GetOrgNotifyWebhooks(ctx context.Context, _ *OrgNotifyWebhookListInput) (*NotifyWebhookListOutput, error) {
	hooks, err := listNotifyWebhooks(ctx, orgWebhookOwner(ctx))
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookListOutput{Body: hooks}, nil
}

// GetOrgNotifyWebhook returns a notification webhook of an organization.
func GetOrgNotifyWebhook(ctx context.Context, input *OrgNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := getNotifyWebhook(ctx, orgWebhookOwner(ctx), input.WebhookID)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// PostOrgNotifyWebhook creates a notification webhook of an organization.
func PostOrgNotifyWebhook(ctx context.Context, input *PostOrgNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := createNotifyWebhook(ctx, orgWebhookOwner(ctx), &input.Body)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// PatchOrgNotifyWebhook updates a notification webhook of an organization.
func PatchOrgNotifyWebhook(ctx context.Context, input *PatchOrgNotifyWebhookInput) (*NotifyWebhookOutput, error) {
	w, err := patchNotifyWebhook(ctx, orgWebhookOwner(ctx), input.WebhookID, &input.Body)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookOutput{Body: w}, nil
}

// DeleteOrgNotifyWebhook deletes a notification webhook of an organization.
func DeleteOrgNotifyWebhook(ctx context.Context, input *OrgNotifyWebhookInput) (*struct{}, error) {
	return nil, deleteNotifyWebhook(ctx, orgWebhookOwner(ctx), input.WebhookID)
}

// PostOrgNotifyWebhookTest sends a test message to a notification webhook of an organization.
func PostOrgNotifyWebhookTest(ctx context.Context, input *OrgNotifyWebhookInput) (*NotifyWebhookTestOutput, error) {
	result, err := testNotifyWebhook(ctx, orgWebhookOwner(ctx), input.WebhookID)
	if err != nil {
		return nil, err
	}
	return &NotifyWebhookTestOutput{Body: result}, nil
}
