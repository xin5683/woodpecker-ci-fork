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

package artifact

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/cli/common"
	"codefloe.com/crowci/crow/v7/crow-go/crow"
	crow_mocks "codefloe.com/crowci/crow/v7/crow-go/crow/mocks"
)

// run runs action as a command with args and returns what it wrote.
func run(t *testing.T, action func(*cli.Command) error, flags []cli.Flag, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	command := &cli.Command{
		Name:   "test",
		Writer: &out,
		Flags:  flags,
		Action: func(_ context.Context, c *cli.Command) error { return action(c) },
	}
	err := command.Run(context.Background(), append([]string{"test"}, args...))
	return out.String(), err
}

func TestList(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	client.On("RepoArtifactList", int64(1), int64(9), mock.Anything).Return(&crow.RepoArtifacts{
		Enabled: true,
		Entries: []*crow.Artifact{{ID: 3, PipelineID: 9, Name: "dist", Size: 2048, SHA256: "abc"}},
	}, nil)

	var out, errOut bytes.Buffer
	flags := append(common.OutputFlags("table"), &cli.Int64Flag{Name: "pipeline-id"})
	_, err := run(t, func(c *cli.Command) error { return listWithClient(c, client, &out, &errOut) }, flags,
		"--pipeline-id", "9", "--output", "table=ID,Name,Size,SHA256", "1")
	require.NoError(t, err)
	assert.Equal(t, "ID  NAME  SIZE     SHA256\n3   dist  2.0 KiB  abc\n", out.String())
	assert.Empty(t, errOut.String())
}

func TestListPaginates(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	full := make([]*crow.Artifact, perPage)
	for i := range full {
		full[i] = &crow.Artifact{ID: int64(i + 1), Name: "part"}
	}
	onPage := func(page int) any {
		return mock.MatchedBy(func(opt crow.ListOptions) bool { return opt.Page == page && opt.PerPage == perPage })
	}
	client.On("RepoArtifactList", int64(1), int64(0), onPage(1)).Return(&crow.RepoArtifacts{Enabled: true, Entries: full}, nil)
	client.On("RepoArtifactList", int64(1), int64(0), onPage(2)).Return(&crow.RepoArtifacts{
		Enabled: true,
		Entries: []*crow.Artifact{{ID: perPage + 1, Name: "last"}},
	}, nil)

	var out, errOut bytes.Buffer
	_, err := run(t, func(c *cli.Command) error { return listWithClient(c, client, &out, &errOut) }, common.OutputFlags("table"),
		"--output", "go-template={{len .Entries}} {{.Enabled}}", "1")
	require.NoError(t, err)
	assert.Equal(t, "51 true\n", out.String())
}

func TestListDisabled(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	client.On("RepoArtifactList", int64(1), int64(0), mock.Anything).Return(&crow.RepoArtifacts{}, nil)

	var out, errOut bytes.Buffer
	_, err := run(t, func(c *cli.Command) error { return listWithClient(c, client, &out, &errOut) }, common.OutputFlags("table"), "1")
	require.NoError(t, err)
	assert.Contains(t, errOut.String(), "artifacts are disabled")
}

func TestDownload(t *testing.T) {
	flags := []cli.Flag{&cli.StringFlag{Name: "output"}}
	body := func() io.ReadCloser { return io.NopCloser(strings.NewReader("archive")) }

	client := crow_mocks.NewMockClient(t)
	client.On("RepoArtifactDownload", int64(1), int64(3)).Return(body(), nil).Once()
	out, err := run(t, func(c *cli.Command) error { return downloadWithClient(c, client) }, flags, "--output", "-", "1", "3")
	require.NoError(t, err)
	assert.Equal(t, "archive", out)

	file := filepath.Join(t.TempDir(), "dist.tar.zst")
	client.On("RepoArtifactDownload", int64(1), int64(3)).Return(body(), nil).Once()
	out, err = run(t, func(c *cli.Command) error { return downloadWithClient(c, client) }, flags, "--output", file, "1", "3")
	require.NoError(t, err)
	assert.Contains(t, out, "Wrote 7 B")
	assert.FileExists(t, file)
}

func TestRemove(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	client.On("RepoArtifactDelete", int64(1), int64(3)).Return(nil)
	out, err := run(t, func(c *cli.Command) error { return removeWithClient(c, client) }, nil, "1", "3")
	require.NoError(t, err)
	assert.Contains(t, out, "Successfully removed artifact 3")

	_, err = run(t, func(c *cli.Command) error { return removeWithClient(c, client) }, nil, "1", "nope")
	assert.ErrorContains(t, err, "invalid artifact id")
	_, err = run(t, func(c *cli.Command) error { return removeWithClient(c, client) }, nil, "1")
	assert.ErrorContains(t, err, "expected arguments")
}

func TestPurge(t *testing.T) {
	client := crow_mocks.NewMockClient(t)
	client.On("RepoArtifactPurge", int64(1)).Return(&crow.BuildCacheCleanup{ArtifactsRemoved: 2, ArtifactsFreed: 2048}, nil)
	out, err := run(t, func(c *cli.Command) error { return purgeWithClient(c, client) }, nil, "1")
	require.NoError(t, err)
	assert.Equal(t, "Removed 2 artifacts (2.0 KiB) of repository 1\n", out)

	_, err = run(t, func(c *cli.Command) error { return purgeWithClient(c, client) }, nil)
	assert.ErrorContains(t, err, "expected argument")
}
