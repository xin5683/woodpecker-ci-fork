//go:build integration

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

package docker

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

// TestDockerWorkflowLifecycle requires a running Linux Docker daemon.
func TestDockerWorkflowLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cl, err := client.New(client.FromEnv)
	require.NoError(t, err)
	defer cl.Close()
	info, err := cl.Info(ctx, client.InfoOptions{})
	require.NoError(t, err)
	if info.Info.OSType != "linux" {
		t.Skip("requires Linux containers")
	}
	e := &docker{client: cl, info: info.Info, config: config{workspaceInitImage: "alpine:3.23"}}
	id := uuid.NewString()
	name := "crow_" + id + "_default"
	step := &backend.Step{
		UUID: id, Name: "sdk-smoke", Image: "alpine:3.23", Pull: true,
		WorkspaceBase: "/workspace", WorkingDir: "/workspace/repo",
		Volumes:  []string{name + ":/workspace"},
		Networks: []backend.Conn{{Name: name, Aliases: []string{"sdk-smoke"}}},
		Commands: []string{"test -w /workspace/repo", "echo sdk-stdout", "echo sdk-stderr >&2", "exit 7"},
		DNS:      []string{"9.9.9.9"},
	}
	conf := &backend.Config{
		Volume: name, Network: name, TempVolumes: []string{name + "_temp"},
		Stages: []*backend.Stage{{Steps: []*backend.Step{step}}},
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cleanupCancel()
		assert.NoError(t, e.DestroyWorkflow(cleanupCtx, conf, id))
	}()
	require.NoError(t, e.Ping(ctx))
	require.NoError(t, e.SetupWorkflow(ctx, conf, id))
	require.NoError(t, e.StartStep(ctx, step, id))
	state, err := e.WaitStep(ctx, step, id)
	require.NoError(t, err)
	assert.Equal(t, 7, state.ExitCode)
	assert.True(t, state.Exited)
	assert.False(t, state.OOMKilled)
	logs, err := e.TailStep(ctx, step, id)
	require.NoError(t, err)
	output, err := io.ReadAll(logs)
	require.NoError(t, err)
	require.NoError(t, logs.Close())
	assert.Contains(t, string(output), "\x01sdk-stdout\n")
	assert.Contains(t, string(output), "\x02sdk-stderr\n")
	require.NoError(t, e.ResumeStep(ctx, step, id))
	require.NoError(t, e.DestroyStep(ctx, step, id))
	require.NoError(t, e.DestroyWorkflow(ctx, conf, id))
	_, err = cl.ContainerInspect(ctx, toContainerName(step), client.ContainerInspectOptions{})
	require.Error(t, err)
	_, err = cl.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	require.Error(t, err)
	_, err = cl.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	require.Error(t, err)
}

// TestDockerReadHostFile requires a running Linux Docker daemon on this machine,
// since the file is written locally and read back through the daemon.
func TestDockerReadHostFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cl, err := client.New(client.FromEnv)
	require.NoError(t, err)
	defer cl.Close()
	info, err := cl.Info(ctx, client.InfoOptions{})
	require.NoError(t, err)
	if info.Info.OSType != "linux" {
		t.Skip("requires Linux containers")
	}
	e := &docker{client: cl, info: info.Info}

	dir := t.TempDir()
	hostFile := filepath.Join(dir, "host.yaml")
	require.NoError(t, os.WriteFile(hostFile, []byte("id: box\n"), 0o644))

	got, err := e.ReadHostFile(ctx, hostFile)
	require.NoError(t, err)
	assert.Equal(t, "id: box\n", string(got))

	// Editors replace the file rather than writing it in place.
	require.NoError(t, os.WriteFile(hostFile+".new", []byte("id: other\n"), 0o644))
	require.NoError(t, os.Rename(hostFile+".new", hostFile))
	got, err = e.ReadHostFile(ctx, hostFile)
	require.NoError(t, err)
	assert.Equal(t, "id: other\n", string(got))

	_, err = e.ReadHostFile(ctx, filepath.Join(dir, "missing.yaml"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = e.ReadHostFile(ctx, filepath.Join(dir, "missing-dir", "host.yaml"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

// TestDockerHostLedger requires a running Linux Docker daemon on this machine.
func TestDockerHostLedger(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cl, err := client.New(client.FromEnv)
	require.NoError(t, err)
	defer cl.Close()
	info, err := cl.Info(ctx, client.InfoOptions{})
	require.NoError(t, err)
	if info.Info.OSType != "linux" {
		t.Skip("requires Linux containers")
	}

	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o1777))
	first := &docker{client: cl, info: info.Info}
	t.Cleanup(func() {
		if probe := first.ledgerProbe.Load(); probe != nil {
			_, _ = cl.ContainerRemove(context.WithoutCancel(ctx), probe.id, client.ContainerRemoveOptions{Force: true})
		}
	})

	require.NoError(t, first.WriteLedger(ctx, dir, "a.json", []byte(`{"workflows":1}`)))
	written, err := os.ReadFile(filepath.Join(dir, "a.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"workflows":1}`, string(written), "the entry lands in the host directory")

	// An agent running natively writes next to it.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.json"), []byte(`{"workflows":2}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".b.json.tmp"), []byte(`partial`), 0o644))

	// A second agent on the daemon shares the probe container.
	second := &docker{client: cl, info: info.Info}
	entries, err := second.ReadLedger(ctx, dir)
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{"a.json": []byte(`{"workflows":1}`), "b.json": []byte(`{"workflows":2}`)}, entries)
	assert.Equal(t, first.ledgerProbe.Load().id, second.ledgerProbe.Load().id)

	// Overwrite and read back.
	require.NoError(t, second.WriteLedger(ctx, dir, "a.json", []byte(`{"workflows":0}`)))
	entries, err = first.ReadLedger(ctx, dir)
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"workflows":0}`), entries["a.json"])

	_, err = (&docker{client: cl, info: info.Info}).ReadLedger(ctx, filepath.Join(dir, "missing"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}
