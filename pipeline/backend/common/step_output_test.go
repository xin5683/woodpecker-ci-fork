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

package common

import (
	"archive/tar"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestStepOutputArchive(t *testing.T) {
	archive, err := StepOutputArchive()
	require.NoError(t, err)

	tr := tar.NewReader(bytes.NewReader(archive))
	var entries []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		entries = append(entries, hdr.Name)
		if hdr.Typeflag == tar.TypeReg {
			assert.Equal(t, "/"+hdr.Name, StepOutputPath)
			assert.Equal(t, int64(0o666), hdr.Mode)
		}
	}
	assert.Equal(t, []string{".crow/", ".crow/step-output"}, entries)
}

func TestReadStepOutputArchive(t *testing.T) {
	archiveOf := func(content string) io.Reader {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: "step-output", Mode: 0o666, Size: int64(len(content)), Typeflag: tar.TypeReg}))
		_, err := tw.Write([]byte(content))
		require.NoError(t, err)
		require.NoError(t, tw.Close())
		return &buf
	}

	data, err := ReadStepOutputArchive(archiveOf("tag=1\n"))
	require.NoError(t, err)
	assert.Equal(t, "tag=1\n", string(data))

	// Oversized files are cut one byte past the limit so the caller can reject them.
	data, err = ReadStepOutputArchive(archiveOf(strings.Repeat("x", 2*types.MaxStepOutputSize)))
	require.NoError(t, err)
	assert.Len(t, data, types.MaxStepOutputSize+1)
}
