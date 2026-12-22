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

package idtoken

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"codefloe.com/crowci/crow/v7/server/model"
)

// Claims is the claim set of an ID token. Crow's own claims are strings, as
// GitHub's are, so trust policies and Vault/OpenBao bound claims compare them
// without type conversion.
type Claims struct {
	jwt.RegisteredClaims
	// Audience shadows the embedded aud, which jwt encodes as a list even
	// for a single audience.
	Audience Audience `json:"aud,omitempty"`

	Forge                string `json:"forge"`
	ForgeType            string `json:"forge_type"`
	Repository           string `json:"repository"`
	RepositoryID         string `json:"repository_id"`
	RepositoryForgeID    string `json:"repository_forge_id"`
	RepositoryOwner      string `json:"repository_owner"`
	RepositoryOwnerID    string `json:"repository_owner_id"`
	RepositoryVisibility string `json:"repository_visibility"`
	Event                string `json:"event"`
	Ref                  string `json:"ref"`
	RefType              string `json:"ref_type"`
	Branch               string `json:"branch,omitempty"`
	Commit               string `json:"commit"`
	PipelineNumber       string `json:"pipeline_number"`
	PipelineID           string `json:"pipeline_id"`
	PipelineURL          string `json:"pipeline_url"`
	Workflow             string `json:"workflow"`
	Step                 string `json:"step"`
	Actor                string `json:"actor"`
	Environment          string `json:"environment,omitempty"`
	DeployTask           string `json:"deploy_task,omitempty"`
	Cron                 string `json:"cron,omitempty"`
}

// Audience is the aud claim: a string for one audience, as GitHub and GitLab
// send it, and a list for several.
type Audience []string

// MarshalJSON implements json.Marshaler.
func (a Audience) MarshalJSON() ([]byte, error) {
	if len(a) == 1 {
		return json.Marshal(a[0])
	}
	return json.Marshal([]string(a))
}

// SupportedClaims lists the claims of an ID token for the discovery document.
var SupportedClaims = []string{
	"iss", "sub", "aud", "exp", "iat", "nbf", "jti",
	"forge", "forge_type",
	"repository", "repository_id", "repository_forge_id",
	"repository_owner", "repository_owner_id", "repository_visibility",
	"event", "ref", "ref_type", "branch", "commit",
	"pipeline_number", "pipeline_id", "pipeline_url",
	"workflow", "step", "actor",
	"environment", "deploy_task", "cron",
}

// Ref types of the ref_type claim.
const (
	RefTypeBranch      = "branch"
	RefTypeTag         = "tag"
	RefTypePullRequest = "pull_request"
)

// ClaimsFor builds the claims of a token for one step of a pipeline. The
// server host is the public URL of the Crow server, used for pipeline_url.
// Every caller that mints tokens for a pipeline uses it, so tokens carry the
// same claims whoever asks for them.
func ClaimsFor(serverHost string, forge *model.Forge, repo *model.Repo, pipeline *model.Pipeline, workflowName, stepName string) Claims {
	c := Claims{
		Repository:           repo.FullName,
		RepositoryID:         strconv.FormatInt(repo.ID, 10),
		RepositoryForgeID:    string(repo.ForgeRemoteID),
		RepositoryOwner:      repo.Owner,
		RepositoryOwnerID:    strconv.FormatInt(repo.OrgID, 10),
		RepositoryVisibility: string(repo.Visibility),
		Event:                string(pipeline.Event),
		Ref:                  pipeline.Ref,
		RefType:              refType(pipeline),
		Branch:               pipeline.Branch,
		Commit:               pipeline.Commit,
		PipelineNumber:       strconv.FormatInt(pipeline.Number, 10),
		PipelineID:           strconv.FormatInt(pipeline.ID, 10),
		PipelineURL:          fmt.Sprintf("%s/repos/%d/pipeline/%d", strings.TrimRight(serverHost, "/"), repo.ID, pipeline.Number),
		Workflow:             workflowName,
		Step:                 stepName,
		Actor:                pipeline.Sender,
	}
	if forge != nil {
		c.Forge = ForgeHost(forge)
		c.ForgeType = string(forge.Type)
	}
	if c.RefType == RefTypeTag {
		c.Branch = ""
	}
	switch pipeline.Event {
	case model.EventDeploy:
		c.Environment = pipeline.DeployTo
		c.DeployTask = pipeline.DeployTask
	case model.EventCron:
		// The sender of a cron pipeline is the name of the cron job.
		c.Cron = pipeline.Sender
	}
	c.Subject = Subject(repo, pipeline)
	return c
}

// Subject returns the sub claim, laid out like GitHub's:
//
//	repo:<owner>/<name>:environment:<env>  deployments with a target
//	repo:<owner>/<name>:pull_request       pull request events
//	repo:<owner>/<name>:ref:<ref>          every other event
//
// The forge is not part of it: each forge has its own issuer.
func Subject(repo *model.Repo, pipeline *model.Pipeline) string {
	prefix := "repo:" + repo.FullName
	switch {
	case pipeline.Event == model.EventDeploy && pipeline.DeployTo != "":
		return prefix + ":environment:" + pipeline.DeployTo
	case isPullRequestEvent(pipeline.Event):
		return prefix + ":pull_request"
	default:
		return prefix + ":ref:" + pipeline.Ref
	}
}

// ForgeHost returns the public host of a forge, with its port if it has one.
func ForgeHost(forge *model.Forge) string {
	raw := forge.URL
	if forge.OAuthHost != "" {
		raw = forge.OAuthHost
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}

func refType(pipeline *model.Pipeline) string {
	switch {
	case isPullRequestEvent(pipeline.Event):
		return RefTypePullRequest
	case pipeline.Event == model.EventTag || pipeline.Event == model.EventRelease || strings.HasPrefix(pipeline.Ref, "refs/tags/"):
		return RefTypeTag
	default:
		return RefTypeBranch
	}
}

func isPullRequestEvent(event model.WebhookEvent) bool {
	switch event {
	case model.EventPull, model.EventPullClosed, model.EventPullMerged, model.EventPullEdited:
		return true
	default:
		return false
	}
}
