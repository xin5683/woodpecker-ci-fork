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

package buildcache

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

const testDigest = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

var artifactAccess = Access{RepoID: 1, OrgID: 5, PipelineID: 2, WorkflowID: 3, ReadScopes: []string{"refs/heads/main"}, WriteScope: "refs/heads/main"}

func artifactFixture(t *testing.T, config ArtifactConfig) *fixture {
	t.Helper()
	config.Enabled = true
	config.BlobURL = "https://ci.example.com/api/v1/cache/artifacts/blobs"
	if config.MaxRetentionDays == 0 {
		config.MaxRetentionDays = 90
	}
	return newFixture(t, Config{Artifacts: config})
}

// upload stores data as an artifact the way the plugin does.
func (f *fixture) upload(ctx context.Context, t *testing.T, access Access, name, data string, days int) *model.Artifact {
	t.Helper()
	_, entry, err := f.service.ReserveArtifact(ctx, access, name, days, int64(len(data)))
	require.NoError(t, err)
	require.NoError(t, f.service.WriteArtifact(ctx, access, entry.ID, strings.NewReader(data)))
	committed, err := f.service.CommitArtifact(ctx, access, entry.ID, "", testDigest)
	require.NoError(t, err)
	return committed
}

func (f *fixture) artifactUsage(t *testing.T) *model.BuildCacheUsageCounts {
	t.Helper()
	sum, err := f.store.BuildCacheUsageSum(model.BuildCacheUsageFilter{BucketID: model.BuildCacheAnyStorage})
	require.NoError(t, err)
	return sum
}

func TestArtifactRoundTrip(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})

	reservation, entry, err := f.service.ReserveArtifact(ctx, artifactAccess, "logs", 7, 5)
	require.NoError(t, err)
	assert.Contains(t, reservation.URL, "/artifacts/blobs/")
	require.NoError(t, f.service.WriteArtifact(ctx, artifactAccess, entry.ID, strings.NewReader("hello")))

	// Not visible before it is committed.
	repo := &model.Repo{ID: 1, OrgID: 5}
	_, err = f.service.DownloadArtifact(ctx, repo, entry.ID)
	assert.ErrorIs(t, err, ErrNotFound)

	committed, err := f.service.CommitArtifact(ctx, artifactAccess, entry.ID, "", testDigest)
	require.NoError(t, err)
	assert.True(t, committed.Committed)
	assert.Equal(t, f.now.Add(7*day).Unix(), committed.Expires)

	// A commit retried after a lost answer succeeds and counts once.
	_, err = f.service.CommitArtifact(ctx, artifactAccess, entry.ID, "", testDigest)
	require.NoError(t, err)
	assert.Equal(t, int64(1), f.artifactUsage(t).ArtifactUploads)
	assert.Equal(t, int64(5), f.artifactUsage(t).ArtifactIngress)
	assert.Zero(t, f.artifactUsage(t).Ingress, "artifact traffic must not count as cache traffic")

	download, err := f.service.DownloadArtifact(ctx, repo, entry.ID)
	require.NoError(t, err)
	body, err := io.ReadAll(download.Body)
	require.NoError(t, err)
	require.NoError(t, download.Body.Close())
	assert.Equal(t, "hello", string(body))
	assert.Equal(t, int64(5), f.artifactUsage(t).ArtifactEgress)
	assert.Zero(t, f.artifactUsage(t).Egress)

	listed, err := f.service.ListArtifacts(1, 2, nil)
	require.NoError(t, err)
	assert.Len(t, listed, 1)

	// Another repo cannot reach it.
	_, err = f.service.DownloadArtifact(ctx, &model.Repo{ID: 9}, entry.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, f.service.DeleteArtifact(ctx, 9, entry.ID), ErrNotFound)
}

func TestArtifactDisabled(t *testing.T) {
	f := newFixture(t, Config{})
	_, _, err := f.service.ReserveArtifact(context.Background(), artifactAccess, "logs", 7, 5)
	assert.ErrorIs(t, err, ErrArtifactsDisabled)
}

func TestUnapprovedForksCannotUploadArtifacts(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})

	fork := artifactAccess
	fork.UnapprovedFork = true
	_, _, err := f.service.ReserveArtifact(ctx, fork, "logs", 7, 5)
	assert.ErrorIs(t, err, ErrArtifactsNeedApproval)

	// Nor can a fork finish an upload of the same workflow.
	_, entry, err := f.service.ReserveArtifact(ctx, artifactAccess, "logs", 7, 5)
	require.NoError(t, err)
	assert.ErrorIs(t, f.service.WriteArtifact(ctx, fork, entry.ID, strings.NewReader("hello")), ErrNotFound)
	_, err = f.service.CommitArtifact(ctx, fork, entry.ID, "", testDigest)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestForkApproval(t *testing.T) {
	const ref = "refs/pull/1/head"
	f := artifactFixture(t, ArtifactConfig{})
	f.store.repos[1] = &model.Repo{ID: 1, Branch: "main"}
	f.store.workflows[3] = &model.Workflow{ID: 3, PipelineID: 2, State: model.StatusRunning}
	raw, err := f.service.MintToken(3)
	require.NoError(t, err)

	unapproved := func(pipeline *model.Pipeline) bool {
		t.Helper()
		pipeline.ID, pipeline.RepoID, pipeline.Event, pipeline.Ref = 2, 1, model.EventPull, ref
		f.store.pipelines[2] = pipeline
		access, err := f.service.Authorize(raw)
		require.NoError(t, err)
		return access.UnapprovedFork
	}

	assert.False(t, unapproved(&model.Pipeline{}), "not from a fork")
	assert.True(t, unapproved(&model.Pipeline{FromFork: true}), "nobody approved it, which includes repos requiring no approval")
	assert.False(t, unapproved(&model.Pipeline{FromFork: true, Reviewer: "maintainer"}), "approved once")

	require.NoError(t, f.store.ApprovedPullRequestCreate(&model.ApprovedPullRequest{RepoID: 1, Ref: ref, ApprovedBy: "maintainer"}))
	assert.False(t, unapproved(&model.Pipeline{FromFork: true}), "always approved")
}

func TestReserveArtifactRules(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{MaxRetentionDays: 30})

	for name, reserve := range map[string]func() error{
		"bad name":      func() error { _, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "a/b", 7, 5); return err },
		"no retention":  func() error { _, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "a", 0, 5); return err },
		"too long":      func() error { _, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "a", 31, 5); return err },
		"empty archive": func() error { _, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "a", 7, 0); return err },
	} {
		assert.ErrorIs(t, reserve(), ErrInvalidArtifact, name)
	}

	committed := f.upload(ctx, t, artifactAccess, "logs", "data", 7)
	_, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "logs", 7, 5)
	assert.ErrorIs(t, err, ErrExists, "a committed artifact is immutable")
	got, err := f.store.ArtifactGet(committed.ID)
	require.NoError(t, err)
	assert.True(t, got.Committed)

	// A retry replaces its own failed upload instead of being blocked by it.
	_, pending, err := f.service.ReserveArtifact(ctx, artifactAccess, "report", 7, 5)
	require.NoError(t, err)
	_, retried, err := f.service.ReserveArtifact(ctx, artifactAccess, "report", 7, 5)
	require.NoError(t, err)
	assert.NotEqual(t, pending.ID, retried.ID)
}

func TestArtifactCommitChecks(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})

	_, entry, err := f.service.ReserveArtifact(ctx, artifactAccess, "logs", 7, 5)
	require.NoError(t, err)
	_, err = f.service.CommitArtifact(ctx, artifactAccess, entry.ID, "", "not-a-digest")
	assert.ErrorIs(t, err, ErrInvalidArtifact)
	_, err = f.service.CommitArtifact(ctx, artifactAccess, entry.ID, "", testDigest)
	assert.Error(t, err, "nothing was uploaded")

	// An object of another size is dropped: limits only saw the reserved size.
	object := filepath.Join(f.root, artifactObject(entry))
	require.NoError(t, os.MkdirAll(filepath.Dir(object), 0o755))
	require.NoError(t, os.WriteFile(object, []byte("much longer than reserved"), 0o600))
	_, err = f.service.CommitArtifact(ctx, artifactAccess, entry.ID, "", testDigest)
	assert.ErrorIs(t, err, ErrArtifactSizeMismatch)
	assert.NoFileExists(t, object)
}

func TestArtifactQuotaNeverEvicts(t *testing.T) {
	for name, config := range map[string]ArtifactConfig{
		"repo":  {MaxRepoSize: 10},
		"org":   {MaxOrgSize: 10},
		"total": {MaxTotalSize: 10},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			f := artifactFixture(t, config)
			require.NoError(t, f.store.CreateRepo(&model.Repo{ID: 1, OrgID: 5, UserID: 1, Owner: "o", Name: "r", FullName: "o/r", ForgeRemoteID: "1"}))
			kept := f.upload(ctx, t, artifactAccess, "first", "12345678", 7)

			_, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "second", 7, 3)
			assert.ErrorIs(t, err, ErrArtifactQuotaExceeded)
			_, err = f.store.ArtifactGet(kept.ID)
			assert.NoError(t, err, "a full quota must not evict what is kept")

			// Pending uploads hold their room too.
			_, _, err = f.service.ReserveArtifact(ctx, artifactAccess, "second", 7, 2)
			require.NoError(t, err)
			_, _, err = f.service.ReserveArtifact(ctx, artifactAccess, "third", 7, 1)
			assert.ErrorIs(t, err, ErrArtifactQuotaExceeded)
		})
	}
}

func TestArtifactLimitsAreSeparateFromTheCache(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	require.NoError(t, f.store.CreateRepo(&model.Repo{ID: 1, OrgID: 5, UserID: 1, Owner: "o", Name: "r", FullName: "o/r", ForgeRemoteID: "1"}))
	require.NoError(t, f.service.SetOrgSettings(ctx, &model.BuildCacheSettings{OrgID: 5, ArtifactMaxSize: 3, ArtifactMaxEgress: 4}))

	limits, err := f.service.OrgLimits(5)
	require.NoError(t, err)
	assert.Equal(t, int64(3), limits.ArtifactMaxSize)
	assert.Zero(t, limits.MaxSize)

	_, _, err = f.service.ReserveArtifact(ctx, artifactAccess, "big", 7, 4)
	assert.ErrorIs(t, err, ErrArtifactQuotaExceeded)

	entry := f.upload(ctx, t, artifactAccess, "logs", "abc", 7)
	repo := &model.Repo{ID: 1, OrgID: 5}
	download, err := f.service.DownloadArtifact(ctx, repo, entry.ID)
	require.NoError(t, err)
	require.NoError(t, download.Body.Close())

	_, err = f.service.DownloadArtifact(ctx, repo, entry.ID)
	assert.ErrorIs(t, err, ErrEgressExceeded, "3 + 3 bytes exceed the monthly limit of 4")
}

func TestArtifactCleanup(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})

	expired := f.upload(ctx, t, artifactAccess, "expired", "12345", 1)
	kept := f.upload(ctx, t, artifactAccess, "kept", "12345", 30)
	_, abandoned, err := f.service.ReserveArtifact(ctx, artifactAccess, "abandoned", 30, 5)
	require.NoError(t, err)

	f.now = f.now.Add(2 * 24 * time.Hour)
	result, err := f.service.Cleanup(ctx)
	require.NoError(t, err)
	assert.Equal(t, CleanupResult{ArtifactsRemoved: 2, ArtifactsFreed: 10}, result, "artifacts are counted apart from caches")

	remaining, err := f.store.ArtifactListAll(model.ArtifactFilter{RepoID: 1})
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	assert.Equal(t, kept.ID, remaining[0].ID)
	assert.NoFileExists(t, filepath.Join(f.root, artifactObject(expired)))
	assert.NoFileExists(t, filepath.Join(f.root, artifactObject(abandoned)))
	assert.FileExists(t, filepath.Join(f.root, artifactObject(kept)))
}

func TestExpiredArtifactIsHidden(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	entry := f.upload(ctx, t, artifactAccess, "logs", "abc", 1)

	f.now = f.now.Add(2 * day)
	_, err := f.service.DownloadArtifact(ctx, &model.Repo{ID: 1}, entry.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	listed, err := f.service.ListArtifacts(1, 0, nil)
	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestPurgeArtifacts(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	entry := f.upload(ctx, t, artifactAccess, "logs", "abc", 7)
	other := artifactAccess
	other.RepoID, other.WorkflowID = 2, 4
	kept := f.upload(ctx, t, other, "logs", "abc", 7)

	_, err := f.service.PurgeArtifacts(ctx, model.ArtifactFilter{})
	assert.ErrorIs(t, err, ErrNotFound, "an empty filter must not purge everything")

	result, err := f.service.PurgeArtifacts(ctx, model.ArtifactFilter{RepoID: 1})
	require.NoError(t, err)
	assert.Equal(t, CleanupResult{ArtifactsRemoved: 1, ArtifactsFreed: 3}, result)
	assert.NoFileExists(t, filepath.Join(f.root, artifactObject(entry)))
	assert.FileExists(t, filepath.Join(f.root, artifactObject(kept)))
}

func TestPurgeOrgArtifacts(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	require.NoError(t, f.store.CreateRepo(&model.Repo{ID: 1, OrgID: 5, UserID: 1, Owner: "o", Name: "r", FullName: "o/r", ForgeRemoteID: "1"}))
	require.NoError(t, f.store.CreateRepo(&model.Repo{ID: 2, OrgID: 6, UserID: 1, Owner: "p", Name: "r", FullName: "p/r", ForgeRemoteID: "2"}))
	entry := f.upload(ctx, t, artifactAccess, "logs", "abc", 7)
	_, pending, err := f.service.ReserveArtifact(ctx, artifactAccess, "pending", 7, 4)
	require.NoError(t, err)
	other := artifactAccess
	other.RepoID, other.OrgID, other.WorkflowID = 2, 6, 4
	kept := f.upload(ctx, t, other, "logs", "abc", 7)

	result, err := f.service.PurgeArtifacts(ctx, model.ArtifactFilter{OrgID: 5})
	require.NoError(t, err)
	assert.Equal(t, CleanupResult{ArtifactsRemoved: 2, ArtifactsFreed: 7}, result, "unfinished uploads go too")
	for _, id := range []int64{entry.ID, pending.ID} {
		_, err := f.store.ArtifactGet(id)
		assert.Error(t, err)
	}
	assert.FileExists(t, filepath.Join(f.root, artifactObject(kept)))

	size, entries, err := f.service.ArtifactUsage(model.ArtifactFilter{RepoID: 2})
	require.NoError(t, err)
	assert.Equal(t, int64(3), size)
	assert.Equal(t, int64(1), entries)
}

func TestArtifactsDisabledForOrg(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	kept := f.upload(ctx, t, artifactAccess, "logs", "abc", 7)
	require.NoError(t, f.service.SetOrgSettings(ctx, &model.BuildCacheSettings{OrgID: 5, ArtifactsDisabled: true}))

	_, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "more", 7, 5)
	assert.ErrorIs(t, err, ErrArtifactsOrgDisabled)
	_, err = f.service.DownloadArtifact(ctx, &model.Repo{ID: 1, OrgID: 5}, kept.ID)
	assert.NoError(t, err, "what an org already has stays downloadable")

	other := artifactAccess
	other.OrgID, other.WorkflowID = 6, 4
	_, _, err = f.service.ReserveArtifact(ctx, other, "more", 7, 5)
	assert.NoError(t, err, "other orgs are not affected")
}

func TestArtifactOrgRetention(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{MaxRetentionDays: 30})
	assert.ErrorIs(t, f.service.SetOrgSettings(ctx, &model.BuildCacheSettings{OrgID: 5, ArtifactRetentionDays: 31}), ErrInvalidSettings,
		"an org cannot extend the server maximum")
	assert.ErrorIs(t, f.service.SetOrgSettings(ctx, &model.BuildCacheSettings{OrgID: 5, ArtifactRetentionDays: -1}), ErrInvalidSettings)
	require.NoError(t, f.service.SetOrgSettings(ctx, &model.BuildCacheSettings{OrgID: 5, ArtifactRetentionDays: 3}))

	limits, err := f.service.OrgLimits(5)
	require.NoError(t, err)
	assert.Equal(t, int64(3), limits.ArtifactRetentionDays)

	shortened := f.upload(ctx, t, artifactAccess, "long", "abc", 30)
	assert.Equal(t, f.now.Add(3*day).Unix(), shortened.Expires)
	unchanged := f.upload(ctx, t, artifactAccess, "short", "abc", 1)
	assert.Equal(t, f.now.Add(day).Unix(), unchanged.Expires)

	defaults, err := f.service.OrgLimits(6)
	require.NoError(t, err)
	assert.Equal(t, int64(30), defaults.ArtifactRetentionDays)
}

func TestPurgeCachesKeepsArtifacts(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	entry := f.upload(ctx, t, artifactAccess, "logs", "abc", 7)

	require.NoError(t, f.service.Purge(ctx, 1))
	_, err := f.store.ArtifactGet(entry.ID)
	assert.NoError(t, err)
}

func TestArtifactStorageOutage(t *testing.T) {
	ctx := context.Background()
	f := artifactFixture(t, ArtifactConfig{})
	f.service.storageDown.Store(true)
	_, _, err := f.service.ReserveArtifact(ctx, artifactAccess, "logs", 7, 5)
	assert.ErrorIs(t, err, ErrStorageUnavailable)
}
