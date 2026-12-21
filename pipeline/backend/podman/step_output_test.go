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

package podman

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/backend/common"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestCappedBuffer(t *testing.T) {
	b := &cappedBuffer{limit: 10}
	_, err := b.Write([]byte("12345"))
	require.NoError(t, err)
	_, err = io.Copy(b, bytes.NewReader(make([]byte, 100)))
	require.ErrorIs(t, err, errArchiveTooLarge)
	assert.True(t, b.exceeded)
	assert.Equal(t, 5, b.buf.Len())
}

func TestStepOutputPath(t *testing.T) {
	e := &podman{osType: "linux"}
	assert.Equal(t, common.NullDevice, e.StepOutputPath(&backend.Step{}, "task"))
	assert.Equal(t, common.StepOutputPath, e.StepOutputPath(&backend.Step{CollectOutputs: true}, "task"))
	assert.Empty(t, (&podman{osType: "windows"}).StepOutputPath(&backend.Step{CollectOutputs: true}, "task"))
}
