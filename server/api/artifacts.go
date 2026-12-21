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
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/services/buildcache"
)

// ArtifactReserveRequest announces an archive about to be uploaded.
type ArtifactReserveRequest struct {
	Name          string `json:"name"`
	RetentionDays int    `json:"retention_days"`
	Size          int64  `json:"size"`
	// Multipart is set by steps that can upload in parts.
	Multipart bool `json:"multipart,omitempty"`
}

// ArtifactCommitRequest finishes an upload.
type ArtifactCommitRequest struct {
	ID int64 `json:"id"`
	// UploadID is the upload in parts to assemble, if any.
	UploadID string `json:"upload_id,omitempty"`
	SHA256   string `json:"sha256"`
}

// PostArtifactReserve reserves room for an archive and returns its upload URL.
func PostArtifactReserve(c *gin.Context) {
	service, access, ok := cacheAccess(c)
	if !ok {
		return
	}
	var req ArtifactReserveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	reservation, entry, err := service.ReserveArtifact(c, access, req.Name, req.RetentionDays, req.Size)
	if err != nil {
		cacheError(c, err)
		return
	}
	if req.Multipart {
		if err := service.ArtifactUploadInParts(c, reservation, entry); err != nil {
			// The single upload URL still works.
			log.Warn().Err(err).Int64("id", entry.ID).Msg("could not start an artifact upload in parts")
		}
	}
	c.JSON(http.StatusCreated, CacheReserveResponse{
		ID:       entry.ID,
		URL:      reservation.URL,
		UploadID: reservation.UploadID,
		PartSize: reservation.PartSize,
		PartURLs: reservation.PartURLs,
	})
}

// PostArtifactCommit makes an uploaded archive available.
func PostArtifactCommit(c *gin.Context) {
	service, access, ok := cacheAccess(c)
	if !ok {
		return
	}
	var req ArtifactCommitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	entry, err := service.CommitArtifact(c, access, req.ID, req.UploadID, req.SHA256)
	if err != nil {
		cacheError(c, err)
		return
	}
	c.JSON(http.StatusOK, entry)
}

// PutArtifactBlob receives an archive for server-side storage.
func PutArtifactBlob(c *gin.Context) {
	service, access, ok := cacheAccess(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid artifact id"})
		return
	}
	if err := service.WriteArtifact(c, access, id, c.Request.Body); err != nil {
		cacheError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// purgePipelineArtifacts removes the artifacts of a deleted pipeline. A failure
// only leaves archives behind that expire later, so it is logged, not returned.
func purgePipelineArtifacts(ctx context.Context, pipeline *model.Pipeline) {
	service := server.Config.Services.BuildCache
	if service == nil {
		return
	}
	if _, err := service.PurgeArtifacts(ctx, model.ArtifactFilter{PipelineID: pipeline.ID}); err != nil {
		log.Error().Err(err).Int64("pipeline_id", pipeline.ID).Msg("could not remove artifacts of deleted pipeline")
	}
}

// Repo-facing endpoints for listing, downloading and removing artifacts.

type GetRepoArtifactsInput struct {
	RepoID     int64 `path:"repo_id" doc:"the repository id"`
	PipelineID int64 `query:"pipeline_id" doc:"only list the artifacts of this pipeline (its id, not its number)"`
	PaginationParams
}

// RepoArtifacts is a page of a repository's artifacts.
type RepoArtifacts struct {
	Enabled bool              `json:"enabled" doc:"whether artifacts are enabled on this server"`
	Entries []*model.Artifact `json:"entries"`
} //	@name	RepoArtifacts

type GetRepoArtifactsOutput struct {
	Body RepoArtifacts
}

func GetRepoArtifacts(ctx context.Context, input *GetRepoArtifactsInput) (*GetRepoArtifactsOutput, error) {
	repo := session.Repo(ginCtx(ctx))
	out := &GetRepoArtifactsOutput{Body: RepoArtifacts{Entries: []*model.Artifact{}}}
	service := server.Config.Services.BuildCache
	if service == nil {
		return out, nil
	}
	entries, err := service.ListArtifacts(repo.ID, input.PipelineID, &model.ListOptions{Page: input.Page, PerPage: input.PerPage})
	if err != nil {
		return nil, huma.Error500InternalServerError(err.Error())
	}
	out.Body.Enabled = service.ArtifactsEnabled()
	out.Body.Entries = entries
	return out, nil
}

type DeleteRepoArtifactInput struct {
	RepoID     int64 `path:"repo_id" doc:"the repository id"`
	ArtifactID int64 `path:"artifact_id" doc:"the artifact id"`
}

func DeleteRepoArtifact(ctx context.Context, input *DeleteRepoArtifactInput) (*struct{}, error) {
	repo := session.Repo(ginCtx(ctx))
	service := server.Config.Services.BuildCache
	if service == nil {
		return nil, huma.Error404NotFound("artifacts are not enabled on this server")
	}
	if err := service.DeleteArtifact(ctx, repo.ID, input.ArtifactID); err != nil {
		if errors.Is(err, buildcache.ErrNotFound) {
			return nil, huma.Error404NotFound(err.Error())
		}
		return nil, huma.Error500InternalServerError(err.Error())
	}
	return nil, nil
}

type DeleteRepoArtifactsInput struct {
	RepoID int64 `path:"repo_id" doc:"the repository id"`
}

// DeleteRepoArtifacts removes every artifact of a repository.
func DeleteRepoArtifacts(ctx context.Context, _ *DeleteRepoArtifactsInput) (*CacheCleanupOutput, error) {
	service, err := cacheService()
	if err != nil {
		return nil, err
	}
	result, err := service.PurgeArtifacts(ctx, model.ArtifactFilter{RepoID: session.Repo(ginCtx(ctx)).ID})
	if err != nil {
		return nil, cacheManageError(err)
	}
	return &CacheCleanupOutput{Body: result}, nil
}

// DownloadRepoArtifact sends an artifact, or redirects to the storage when it
// can serve the file itself. It is plain HTTP because the body has an arbitrary size.
func DownloadRepoArtifact(c *gin.Context) {
	service := server.Config.Services.BuildCache
	if service == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": buildcache.ErrArtifactsDisabled.Error()})
		return
	}
	id, err := strconv.ParseInt(c.Param("artifact_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid artifact id"})
		return
	}
	download, err := service.DownloadArtifact(c, session.Repo(c), id)
	if err != nil {
		cacheError(c, err)
		return
	}
	if download.URL != "" {
		c.Redirect(http.StatusFound, download.URL)
		return
	}
	defer download.Body.Close()
	// Archives come from pipelines: a browser must save them, never render them.
	c.DataFromReader(http.StatusOK, download.Entry.Size, "application/zstd", download.Body, map[string]string{
		"Content-Disposition":    fmt.Sprintf("attachment; filename=%q", buildcache.ArtifactFileName(download.Entry)),
		"X-Content-Type-Options": "nosniff",
	})
}
