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
	"testing"

	"github.com/stretchr/testify/assert"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestClaimsFor(t *testing.T) {
	forge := &model.Forge{ID: 2, Type: model.ForgeTypeForgejo, URL: "http://forgejo:3000", OAuthHost: "https://codefloe.com"}
	repo := &model.Repo{ID: 7, OrgID: 3, ForgeRemoteID: "991", Owner: "crowci", Name: "crow", FullName: "crowci/crow", Visibility: model.VisibilityPublic}

	cases := []struct {
		name     string
		pipeline model.Pipeline
		sub      string
		refType  string
		branch   string
		check    func(t *testing.T, c Claims)
	}{
		{
			name:     "push",
			pipeline: model.Pipeline{Event: model.EventPush, Ref: "refs/heads/main", Branch: "main"},
			sub:      "repo:crowci/crow:ref:refs/heads/main",
			refType:  RefTypeBranch,
			branch:   "main",
		},
		{
			name:     "tag",
			pipeline: model.Pipeline{Event: model.EventTag, Ref: "refs/tags/v1.0.0", Branch: "main"},
			sub:      "repo:crowci/crow:ref:refs/tags/v1.0.0",
			refType:  RefTypeTag,
		},
		{
			name:     "pull request",
			pipeline: model.Pipeline{Event: model.EventPull, Ref: "refs/pull/12/head", Branch: "main"},
			sub:      "repo:crowci/crow:pull_request",
			refType:  RefTypePullRequest,
			branch:   "main",
		},
		{
			name:     "closed pull request",
			pipeline: model.Pipeline{Event: model.EventPullClosed, Ref: "refs/pull/12/head", Branch: "main"},
			sub:      "repo:crowci/crow:pull_request",
			refType:  RefTypePullRequest,
			branch:   "main",
		},
		{
			name:     "deployment",
			pipeline: model.Pipeline{Event: model.EventDeploy, Ref: "refs/heads/main", Branch: "main", DeployTo: "production", DeployTask: "migrate"},
			sub:      "repo:crowci/crow:environment:production",
			refType:  RefTypeBranch,
			branch:   "main",
			check: func(t *testing.T, c Claims) {
				assert.Equal(t, "production", c.Environment)
				assert.Equal(t, "migrate", c.DeployTask)
			},
		},
		{
			name:     "deployment without target",
			pipeline: model.Pipeline{Event: model.EventDeploy, Ref: "refs/heads/main", Branch: "main"},
			sub:      "repo:crowci/crow:ref:refs/heads/main",
			refType:  RefTypeBranch,
			branch:   "main",
		},
		{
			name:     "cron",
			pipeline: model.Pipeline{Event: model.EventCron, Ref: "refs/heads/main", Branch: "main", Sender: "nightly"},
			sub:      "repo:crowci/crow:ref:refs/heads/main",
			refType:  RefTypeBranch,
			branch:   "main",
			check: func(t *testing.T, c Claims) {
				assert.Equal(t, "nightly", c.Cron)
				assert.Empty(t, c.Environment)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.pipeline
			p.ID, p.Number, p.Commit = 40, 412, "abc123"
			if p.Sender == "" {
				p.Sender = "pat"
			}
			c := ClaimsFor("https://ci.example.com/", forge, repo, &p, "release", "deploy")
			assert.Equal(t, tc.sub, c.Subject)
			assert.Equal(t, tc.refType, c.RefType)
			assert.Equal(t, tc.branch, c.Branch)
			assert.Equal(t, "codefloe.com", c.Forge)
			assert.Equal(t, "forgejo", c.ForgeType)
			assert.Equal(t, "crowci/crow", c.Repository)
			assert.Equal(t, "7", c.RepositoryID)
			assert.Equal(t, "991", c.RepositoryForgeID)
			assert.Equal(t, "crowci", c.RepositoryOwner)
			assert.Equal(t, "3", c.RepositoryOwnerID)
			assert.Equal(t, "public", c.RepositoryVisibility)
			assert.Equal(t, "412", c.PipelineNumber)
			assert.Equal(t, "40", c.PipelineID)
			assert.Equal(t, "https://ci.example.com/repos/7/pipeline/412", c.PipelineURL)
			assert.Equal(t, "release", c.Workflow)
			assert.Equal(t, "deploy", c.Step)
			assert.Equal(t, "abc123", c.Commit)
			if tc.check != nil {
				tc.check(t, c)
			}
		})
	}
}

func TestForgeHost(t *testing.T) {
	assert.Equal(t, "git.example.com:8443", ForgeHost(&model.Forge{URL: "https://git.example.com:8443/"}))
	assert.Equal(t, "codefloe.com", ForgeHost(&model.Forge{URL: "http://internal", OAuthHost: "https://codefloe.com"}))
}
