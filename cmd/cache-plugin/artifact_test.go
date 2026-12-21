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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/api"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/buildcache"
)

// artifactHarness serves the artifact API on top of the cache harness.
func artifactHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, buildcache.Config{Artifacts: buildcache.ArtifactConfig{Enabled: true, MaxRetentionDays: 90}})
}

func (h *harness) runArtifacts(t *testing.T, workspace string, specs ...artifactSpec) (string, error) {
	t.Helper()
	encoded, err := json.Marshal(specs)
	require.NoError(t, err)
	env := map[string]string{
		"PLUGIN_ARTIFACTS": string(encoded),
		"CI_WORKSPACE":     workspace,
		"CI_CACHE_URL":     h.baseURL,
		"CI_CACHE_TOKEN":   h.token,
	}
	var out bytes.Buffer
	err = runArtifacts(context.Background(), func(k string) string { return env[k] }, &out)
	return out.String(), err
}

func (h *harness) artifacts(t *testing.T) []*model.Artifact {
	t.Helper()
	entries, err := h.store.ArtifactListAll(model.ArtifactFilter{RepoID: 3})
	require.NoError(t, err)
	return entries
}

func TestArtifactUploadRoundTrip(t *testing.T) {
	h := artifactHarness(t)
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")
	writeFile(t, workspace, "dist/sub/notes.txt", "notes")

	out, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 7})
	require.NoError(t, err)
	assert.Contains(t, out, "uploaded dist")

	entries := h.artifacts(t)
	require.Len(t, entries, 1)
	assert.True(t, entries[0].Committed)
	assert.Equal(t, int64(2), entries[0].PipelineID)
	assert.Len(t, entries[0].SHA256, 64)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Params = gin.Params{{Key: "artifact_id", Value: strconv.FormatInt(entries[0].ID, 10)}}
	c.Set("repo", &model.Repo{ID: 3, OrgID: 4})
	api.DownloadRepoArtifact(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, `attachment; filename="dist.tar.zst"`, recorder.Header().Get("Content-Disposition"))
	assert.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))

	restored := t.TempDir()
	extraction, err := extractArchive(recorder.Body, restored, []string{"dist"})
	require.NoError(t, err)
	require.NotNil(t, extraction)
	assert.Equal(t, "binary", readFile(t, restored, "dist/app"))
	assert.Equal(t, "notes", readFile(t, restored, "dist/sub/notes.txt"))
}

func TestArtifactMissingPath(t *testing.T) {
	h := artifactHarness(t)
	workspace := t.TempDir()
	writeFile(t, workspace, "exists", "data")

	_, err := h.runArtifacts(t, workspace, artifactSpec{Name: "a", Paths: []string{"exists", "missing"}, RetentionDays: 7})
	assert.ErrorContains(t, err, "missing does not exist", "by default a missing path fails the step")
	assert.Empty(t, h.artifacts(t))

	out, err := h.runArtifacts(t, workspace, artifactSpec{Name: "a", Paths: []string{"exists", "missing"}, RetentionDays: 7, IfMissing: ifMissingWarn})
	require.NoError(t, err)
	assert.Contains(t, out, "warning: a: path missing does not exist")
	assert.Len(t, h.artifacts(t), 1)

	out, err = h.runArtifacts(t, workspace, artifactSpec{Name: "b", Paths: []string{"missing"}, RetentionDays: 7, IfMissing: ifMissingWarn})
	require.NoError(t, err)
	assert.Contains(t, out, "nothing to upload for b")
	assert.Len(t, h.artifacts(t), 1)
}

func TestArtifactLinkOutsideWorkspace(t *testing.T) {
	h := artifactHarness(t)
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")
	require.NoError(t, os.Symlink("app", filepath.Join(workspace, "dist", "inside")))
	_, err := h.runArtifacts(t, workspace, artifactSpec{Name: "ok", Paths: []string{"dist"}, RetentionDays: 7})
	require.NoError(t, err)

	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(workspace, "dist", "outside")))
	_, err = h.runArtifacts(t, workspace, artifactSpec{Name: "bad", Paths: []string{"dist"}, RetentionDays: 7})
	assert.ErrorContains(t, err, "links outside the workspace")
}

func TestUnapprovedForkSkipsArtifactUpload(t *testing.T) {
	h := artifactHarness(t)
	h.store.fromFork = true
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")

	out, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 7})
	require.NoError(t, err, "a fork's pipeline must not go red for something the contributor cannot fix")
	assert.Contains(t, out, "pull requests from forks need approval to upload artifacts")
	assert.Empty(t, h.artifacts(t))
}

func TestArtifactsDisabledForOrgSkipsUpload(t *testing.T) {
	h := artifactHarness(t)
	require.NoError(t, h.service.SetOrgSettings(t.Context(), &model.BuildCacheSettings{OrgID: 4, ArtifactsDisabled: true}))
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")

	out, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 7})
	require.NoError(t, err)
	assert.Contains(t, out, "warning: artifacts are disabled for this organization, skipping")
	assert.Empty(t, h.artifacts(t))
}

func TestArtifactOrgRetentionIsReported(t *testing.T) {
	h := artifactHarness(t)
	require.NoError(t, h.service.SetOrgSettings(t.Context(), &model.BuildCacheSettings{OrgID: 4, ArtifactRetentionDays: 2}))
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")

	out, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 30})
	require.NoError(t, err)
	entries := h.artifacts(t)
	require.Len(t, entries, 1)
	assert.Contains(t, out, "uploaded dist, kept until "+time.Unix(entries[0].Expires, 0).UTC().Format(time.DateOnly))
	assert.LessOrEqual(t, entries[0].Expires-entries[0].Created, int64(2*24*60*60))
}

func TestArtifactQuotaFailsTheStep(t *testing.T) {
	h := newHarnessWith(t, buildcache.Config{Artifacts: buildcache.ArtifactConfig{Enabled: true, MaxRetentionDays: 90, MaxRepoSize: 1}})
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")

	_, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 7})
	assert.ErrorContains(t, err, "artifact quota exceeded")
}

func TestArtifactsDisabledFailsTheStep(t *testing.T) {
	h := newHarness(t)
	workspace := t.TempDir()
	writeFile(t, workspace, "dist/app", "binary")

	_, err := h.runArtifacts(t, workspace, artifactSpec{Name: "dist", Paths: []string{"dist"}, RetentionDays: 7})
	assert.ErrorContains(t, err, "artifacts are not enabled")
}
