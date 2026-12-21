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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/store/types"
	"codefloe.com/crowci/crow/v7/shared/cachekey"
)

var (
	// ErrArtifactsDisabled means the server does not keep artifacts.
	ErrArtifactsDisabled = errors.New("artifacts are not enabled on this server")
	// ErrInvalidArtifact means the name, retention, size or digest is invalid.
	ErrInvalidArtifact = errors.New("invalid artifact")
	// ErrArtifactQuotaExceeded means the archive does not fit. Unlike caches,
	// artifacts are never evicted to make room.
	ErrArtifactQuotaExceeded = errors.New("artifact quota exceeded")
	// ErrArtifactSizeMismatch means the upload is not as large as reserved.
	ErrArtifactSizeMismatch = errors.New("uploaded artifact does not match its reserved size")
	// ErrArtifactsNeedApproval means a pull request from a fork was not approved.
	ErrArtifactsNeedApproval = errors.New("pull requests from forks need approval to upload artifacts")
	// ErrArtifactsOrgDisabled means an admin switched artifacts off for the org.
	ErrArtifactsOrgDisabled = errors.New("artifacts are disabled for this organization")
)

// artifactCleanupBatch is how many artifacts are removed per cleanup round.
const artifactCleanupBatch = 100

// ArtifactConfig tunes artifacts, which share the storage of the build cache
// but none of its limits.
type ArtifactConfig struct {
	Enabled bool
	// BlobURL is the base URL of the API's artifact blob endpoint.
	BlobURL string
	// MaxRepoSize, MaxTotalSize and MaxOrgSize cap the bytes kept; 0 is unlimited.
	MaxRepoSize  int64
	MaxTotalSize int64
	MaxOrgSize   int64
	// MaxOrgEgress caps the bytes one org downloads per calendar month; 0 is unlimited.
	MaxOrgEgress int64
	// MaxRetentionDays is the longest retention a workflow may ask for.
	MaxRetentionDays int
}

// ArtifactsEnabled reports whether the server keeps artifacts.
func (s *Service) ArtifactsEnabled() bool {
	return s.config.Artifacts.Enabled
}

func artifactObject(entry *model.Artifact) string {
	return fmt.Sprintf("artifacts/%d/%d.tar.zst", entry.RepoID, entry.ID)
}

// ReserveArtifact reserves room for an archive and returns its upload URL. A
// retried step replaces its own unfinished upload. Pull requests from forks
// run untrusted code, so they may only upload once someone approved them. A
// retention beyond the org's maximum is shortened to it.
func (s *Service) ReserveArtifact(ctx context.Context, access Access, name string, retentionDays int, size int64) (*Reservation, *model.Artifact, error) {
	if !s.ArtifactsEnabled() {
		return nil, nil, ErrArtifactsDisabled
	}
	if access.UnapprovedFork {
		return nil, nil, ErrArtifactsNeedApproval
	}
	if cachekey.ValidateArtifactName(name) != nil || size <= 0 ||
		retentionDays < 1 || retentionDays > s.config.Artifacts.MaxRetentionDays {
		return nil, nil, ErrInvalidArtifact
	}
	limits, err := s.OrgLimits(access.OrgID)
	if err != nil {
		return nil, nil, err
	}
	if limits.ArtifactsDisabled {
		return nil, nil, ErrArtifactsOrgDisabled
	}
	retentionDays = min(retentionDays, int(limits.ArtifactRetentionDays))

	existing, err := s.store.ArtifactFind(access.WorkflowID, name)
	switch {
	case errors.Is(err, types.RecordNotExist):
	case err != nil:
		return nil, nil, err
	case existing.Committed:
		return nil, nil, ErrExists
	default:
		if err := s.deleteArtifact(ctx, existing); err != nil {
			return nil, nil, err
		}
	}

	// Artifacts always live in the server's storage: disconnecting an org's
	// bucket deletes what it holds, which retention must survive.
	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return nil, nil, err
	}

	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	if err := s.checkArtifactRoom(access, limits, size); err != nil {
		return nil, nil, err
	}

	now := s.now()
	entry := &model.Artifact{
		RepoID:     access.RepoID,
		PipelineID: access.PipelineID,
		WorkflowID: access.WorkflowID,
		Name:       name,
		Size:       size,
		Created:    now.Unix(),
		Expires:    now.Add(time.Duration(retentionDays) * day).Unix(),
	}
	if err := s.store.ArtifactCreate(entry); err != nil {
		if errors.Is(err, types.ErrConflict) {
			return nil, nil, ErrExists
		}
		return nil, nil, err
	}

	url, err := storage.UploadURL(ctx, artifactObject(entry), s.config.URLExpiry)
	if err != nil {
		return nil, nil, errors.Join(err, s.store.ArtifactDelete(entry.ID))
	}
	if url == "" {
		url = fmt.Sprintf("%s/%d", s.config.Artifacts.BlobURL, entry.ID)
	}
	return &Reservation{URL: url}, entry, nil
}

// checkArtifactRoom checks the repo, org and server limits. Pending uploads
// count, so concurrent uploads cannot claim the same room. The caller holds
// quotaMu; like the cache, replicas can overshoot a limit by concurrent uploads.
func (s *Service) checkArtifactRoom(access Access, limits Limits, size int64) error {
	type check struct {
		limit  int64
		filter model.ArtifactFilter
	}
	checks := []check{
		{s.config.Artifacts.MaxTotalSize, model.ArtifactFilter{}},
		{s.config.Artifacts.MaxRepoSize, model.ArtifactFilter{RepoID: access.RepoID}},
	}
	if access.OrgID != 0 {
		checks = append(checks, check{limits.ArtifactMaxSize, model.ArtifactFilter{OrgID: access.OrgID}})
	}
	for _, check := range checks {
		if check.limit <= 0 {
			continue
		}
		used, err := s.store.ArtifactSize(check.filter)
		if err != nil {
			return err
		}
		if used+size > check.limit {
			return ErrArtifactQuotaExceeded
		}
	}
	return nil
}

// ArtifactUploadInParts switches a reservation to an upload in parts.
func (s *Service) ArtifactUploadInParts(ctx context.Context, r *Reservation, entry *model.Artifact) error {
	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return err
	}
	return startParts(ctx, storage, artifactObject(entry), entry.Size, s.config.URLExpiry, s.config.PartSize, r)
}

// writableArtifact loads an artifact of the workflow.
func (s *Service) writableArtifact(access Access, id int64) (*model.Artifact, error) {
	entry, err := s.store.ArtifactGet(id)
	if errors.Is(err, types.RecordNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if entry.WorkflowID != access.WorkflowID || access.UnapprovedFork {
		return nil, ErrNotFound
	}
	return entry, nil
}

// WriteArtifact stores an upload that goes through the server, accepting at
// most the reserved size.
func (s *Service) WriteArtifact(ctx context.Context, access Access, id int64, r io.Reader) error {
	entry, err := s.writableArtifact(access, id)
	if err != nil {
		return err
	}
	if entry.Committed {
		return ErrNotFound
	}
	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return err
	}
	_, err = storage.Write(ctx, artifactObject(entry), r, entry.Size)
	return err
}

// CommitArtifact makes an uploaded archive available. The digest comes from
// the step: uploads to S3 go straight to the bucket, so the server only checks
// the size. A repeated commit succeeds, as the step retries when an answer is lost.
func (s *Service) CommitArtifact(ctx context.Context, access Access, id int64, uploadID, digest string) (*model.Artifact, error) {
	entry, err := s.writableArtifact(access, id)
	if err != nil {
		return nil, err
	}
	if decoded, err := hex.DecodeString(digest); err != nil || len(decoded) != sha256.Size {
		return nil, ErrInvalidArtifact
	}
	if entry.Committed {
		return entry, nil
	}

	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return nil, err
	}
	if uploadID != "" {
		multipart, ok := storage.(MultipartStorage)
		if !ok {
			return nil, ErrNotFound
		}
		if err := multipart.CompleteMultipart(ctx, artifactObject(entry), uploadID); err != nil {
			return nil, fmt.Errorf("artifact was not uploaded: %w", err)
		}
	}
	size, err := storage.Size(ctx, artifactObject(entry))
	if err != nil {
		return nil, fmt.Errorf("artifact was not uploaded: %w", err)
	}
	if size != entry.Size {
		// Reservations are only checked against the limits at their reserved
		// size, so anything else cannot be kept.
		if err := s.deleteArtifact(ctx, entry); err != nil {
			log.Error().Err(err).Int64("id", entry.ID).Msg("could not delete mismatched artifact")
		}
		return nil, ErrArtifactSizeMismatch
	}

	entry.SHA256 = digest
	entry.Committed = true
	if err := s.store.ArtifactUpdate(entry); err != nil {
		return nil, err
	}
	s.record(access, model.BuildCacheUsageCounts{ArtifactUploads: 1, ArtifactIngress: size})
	return entry, nil
}

// ArtifactDownload is where to get an artifact: a URL when the storage serves
// it, otherwise a stream through the server.
type ArtifactDownload struct {
	Entry *model.Artifact
	URL   string
	Body  io.ReadCloser
}

// ListArtifacts lists the unexpired artifacts of a repo, optionally of one
// pipeline, newest first. Expired ones may wait for the next cleanup.
func (s *Service) ListArtifacts(repoID, pipelineID int64, page *model.ListOptions) ([]*model.Artifact, error) {
	entries, err := s.store.ArtifactList(repoID, pipelineID, page)
	if err != nil {
		return nil, err
	}
	now := s.now().Unix()
	visible := make([]*model.Artifact, 0, len(entries))
	for _, entry := range entries {
		if entry.Expires > now {
			visible = append(visible, entry)
		}
	}
	return visible, nil
}

// ArtifactUsage sums the bytes and number of the artifacts matching filter,
// unfinished uploads included as they take room too.
func (s *Service) ArtifactUsage(filter model.ArtifactFilter) (size, entries int64, err error) {
	all, err := s.store.ArtifactListAll(filter)
	if err != nil {
		return 0, 0, err
	}
	for _, entry := range all {
		size += entry.Size
	}
	return size, int64(len(all)), nil
}

// repoArtifact loads an artifact of a repo.
func (s *Service) repoArtifact(repoID, id int64) (*model.Artifact, error) {
	entry, err := s.store.ArtifactGet(id)
	if errors.Is(err, types.RecordNotExist) || (err == nil && entry.RepoID != repoID) {
		return nil, ErrNotFound
	}
	return entry, err
}

// DownloadArtifact hands out a committed artifact and counts it against the
// monthly egress limit of the repo's org. As for caches, the bytes count when
// the download starts, so an aborted download counts in full.
func (s *Service) DownloadArtifact(ctx context.Context, repo *model.Repo, id int64) (*ArtifactDownload, error) {
	entry, err := s.repoArtifact(repo.ID, id)
	if err != nil {
		return nil, err
	}
	if !entry.Committed || entry.Expires <= s.now().Unix() {
		return nil, ErrNotFound
	}
	if err := s.checkArtifactEgress(repo.OrgID, entry.Size); err != nil {
		return nil, err
	}
	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return nil, err
	}

	download := &ArtifactDownload{Entry: entry}
	object := artifactObject(entry)
	if named, ok := storage.(NamedDownloader); ok {
		download.URL, err = named.NamedDownloadURL(ctx, object, ArtifactFileName(entry), s.config.URLExpiry)
	} else {
		download.URL, err = storage.DownloadURL(ctx, object, s.config.URLExpiry)
	}
	if err != nil {
		return nil, err
	}
	if download.URL == "" {
		if download.Body, err = storage.Open(ctx, object); err != nil {
			return nil, err
		}
	}
	s.record(Access{RepoID: repo.ID, OrgID: repo.OrgID}, model.BuildCacheUsageCounts{ArtifactDownloads: 1, ArtifactEgress: entry.Size})
	return download, nil
}

// ArtifactFileName is the name an artifact is downloaded under.
func ArtifactFileName(entry *model.Artifact) string {
	return entry.Name + ".tar.zst"
}

func (s *Service) checkArtifactEgress(orgID, size int64) error {
	if orgID == 0 {
		return nil
	}
	limits, err := s.OrgLimits(orgID)
	if err != nil || limits.ArtifactMaxEgress <= 0 {
		return err
	}
	used, err := s.store.BuildCacheUsageSum(model.BuildCacheUsageFilter{OrgID: orgID, Since: s.monthStart()})
	if err != nil {
		return err
	}
	if used.ArtifactEgress+size > limits.ArtifactMaxEgress {
		return ErrEgressExceeded
	}
	return nil
}

// DeleteArtifact removes one artifact of a repo.
func (s *Service) DeleteArtifact(ctx context.Context, repoID, id int64) error {
	entry, err := s.repoArtifact(repoID, id)
	if err != nil {
		return err
	}
	return s.deleteArtifact(ctx, entry)
}

// PurgeArtifacts removes the artifacts of a repo, org or pipeline, committed
// or still uploading.
func (s *Service) PurgeArtifacts(ctx context.Context, filter model.ArtifactFilter) (CleanupResult, error) {
	var result CleanupResult
	if filter.RepoID <= 0 && filter.OrgID <= 0 && filter.PipelineID <= 0 {
		// An empty filter would match every artifact on the server.
		return result, ErrNotFound
	}
	entries, err := s.store.ArtifactListAll(filter)
	if err != nil {
		return result, err
	}
	var errs []error
	for _, entry := range entries {
		if err := s.deleteArtifact(ctx, entry); err != nil {
			errs = append(errs, err)
			continue
		}
		result.addArtifact(entry)
	}
	return result, errors.Join(errs...)
}

// deleteArtifact removes the archive before the row, so a failure leaves a row
// the next cleanup retries rather than an archive nothing refers to.
func (s *Service) deleteArtifact(ctx context.Context, entry *model.Artifact) error {
	storage, err := s.storageFor(ctx, model.BuildCacheGlobalStorage)
	if err != nil {
		return err
	}
	object := artifactObject(entry)
	if multipart, ok := storage.(MultipartStorage); ok && !entry.Committed {
		if err := multipart.AbortMultipart(ctx, object); err != nil {
			log.Warn().Err(err).Int64("id", entry.ID).Msg("could not abort the unfinished upload of an artifact")
		}
	}
	if err := storage.Delete(ctx, object); err != nil {
		return fmt.Errorf("delete artifact %d: %w", entry.ID, err)
	}
	if err := s.store.ArtifactDelete(entry.ID); err != nil && !errors.Is(err, types.RecordNotExist) {
		return err
	}
	return nil
}

// cleanupArtifacts removes expired artifacts and abandoned uploads. It stops at
// the first round with a failure, leaving those rows for the next cleanup.
func (s *Service) cleanupArtifacts(ctx context.Context, now time.Time, result *CleanupResult) error {
	for {
		entries, err := s.store.ArtifactListStale(now.Unix(), now.Add(-s.config.PendingTTL).Unix(), artifactCleanupBatch)
		if err != nil {
			return err
		}
		var errs []error
		for _, entry := range entries {
			if err := s.deleteArtifact(ctx, entry); err != nil {
				errs = append(errs, err)
				continue
			}
			result.addArtifact(entry)
		}
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
		if len(entries) < artifactCleanupBatch {
			return nil
		}
	}
}
