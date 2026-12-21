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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// The mode that uploads artifacts. Unlike a cache, an artifact is a result
	// of the run, so problems fail the step.
	modeArtifact = "artifact"
	// The policy that uploads what exists of a declaration with missing paths.
	ifMissingWarn = "warn"
)

// artifactSpec mirrors compiler.ArtifactSpec.
type artifactSpec struct {
	Name          string   `json:"name"`
	Paths         []string `json:"paths"`
	RetentionDays int      `json:"retention_days"`
	IfMissing     string   `json:"if_missing,omitempty"`
}

// runArtifacts uploads the artifacts of PLUGIN_ARTIFACTS. Unapproved pipelines
// from forks and orgs an admin switched artifacts off for may not upload: they
// are skipped with a warning, as the pipeline cannot do anything about it.
func runArtifacts(ctx context.Context, getenv func(string) string, out io.Writer) error {
	var specs []artifactSpec
	if err := json.Unmarshal([]byte(getenv("PLUGIN_ARTIFACTS")), &specs); err != nil {
		return fmt.Errorf("cannot read the artifact configuration: %w", err)
	}
	baseURL, token := getenv("CI_CACHE_URL"), getenv("CI_CACHE_TOKEN")
	if baseURL == "" || token == "" {
		return errors.New("artifacts are not enabled on this Crow server")
	}
	workspace := getenv("CI_WORKSPACE")
	if workspace == "" {
		workspace = "."
	}
	out = &syncWriter{w: out}
	p := &plugin{
		client:    &client{baseURL: baseURL, token: token, http: http.DefaultClient, out: out},
		workspace: workspace,
		out:       out,
	}
	for _, spec := range specs {
		err := p.uploadArtifact(ctx, spec)
		if errors.Is(err, errReadOnly) {
			reason := "pull requests from forks need approval to upload artifacts"
			if denied := (*deniedError)(nil); errors.As(err, &denied) && denied.reason != "" {
				reason = denied.reason
			}
			fmt.Fprintf(out, "warning: %s, skipping\n", reason)
			return nil
		}
		if err != nil {
			return fmt.Errorf("artifact %s: %w", spec.Name, err)
		}
	}
	return nil
}

func (p *plugin) uploadArtifact(ctx context.Context, spec artifactSpec) error {
	if err := checkArtifactLinks(p.workspace, spec.Paths); err != nil {
		return err
	}
	archive, err := os.CreateTemp("", "crow-artifact-*.tar.zst")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	missing, size, err := p.archive(ctx, archive, spec.Paths, spec.Name)
	if err != nil {
		return err
	}
	if len(missing) > 0 && spec.IfMissing != ifMissingWarn {
		return fmt.Errorf("%s does not exist", strings.Join(missing, ", "))
	}
	for _, path := range missing {
		fmt.Fprintf(p.out, "warning: %s: path %s does not exist\n", spec.Name, path)
	}
	if len(missing) == len(spec.Paths) {
		fmt.Fprintf(p.out, "nothing to upload for %s\n", spec.Name)
		return nil
	}

	digest := sha256.New()
	if _, err := io.Copy(digest, archive); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}

	reservation := new(reserveResponse)
	err = p.client.call(ctx, "/artifacts/reserve", map[string]any{
		"name": spec.Name, "retention_days": spec.RetentionDays, "size": size, "multipart": true,
	}, reservation)
	switch {
	case errors.Is(err, errExists):
		// A retried step: this attempt's artifact was already committed.
		fmt.Fprintf(p.out, "%s was already uploaded\n", spec.Name)
		return nil
	case errors.Is(err, errMiss):
		return errors.New("artifacts are not enabled on this Crow server")
	case errors.Is(err, errQuota):
		return errors.New("artifact quota exceeded")
	case err != nil:
		return err
	}

	if err := p.client.upload(ctx, reservation, archive, size); err != nil {
		return fmt.Errorf("upload: %w", err)
	}
	var committed struct {
		Expires int64 `json:"expires"`
	}
	err = p.client.call(ctx, "/artifacts/commit", map[string]any{
		"id": reservation.ID, "upload_id": reservation.UploadID, "sha256": hex.EncodeToString(digest.Sum(nil)),
	}, &committed)
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	// The org's retention may be shorter than the one asked for.
	fmt.Fprintf(p.out, "uploaded %s, kept until %s\n", spec.Name, time.Unix(committed.Expires, 0).UTC().Format(time.DateOnly))
	return nil
}

// checkArtifactLinks refuses symlinks pointing outside the workspace. People
// extract artifacts on their own machines, unlike caches, which are only
// extracted into a workspace.
func checkArtifactLinks(workspace string, paths []string) error {
	for _, p := range paths {
		root := filepath.Join(workspace, filepath.FromSlash(path.Clean(p)))
		err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || d.Type()&fs.ModeSymlink == 0 {
				return err
			}
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(file), target)
			}
			rel, err := filepath.Rel(workspace, target)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%s links outside the workspace", file)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
