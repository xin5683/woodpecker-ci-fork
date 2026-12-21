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
	"errors"
	"fmt"
	"io"
	"path"
	"time"

	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

const (
	// StepOutputDir is the directory of a container that holds the
	// $CI_STEP_OUTPUT file of its step.
	StepOutputDir = "/.crow"
	// StepOutputPath is where $CI_STEP_OUTPUT points in a container.
	StepOutputPath = StepOutputDir + "/step-output"
	// NullDevice discards what a Linux container writes to it.
	NullDevice = "/dev/null"

	// The output directory lets any user create files in it, like /tmp.
	stepOutputDirMode = 0o1777
	// The output file is writable by any user, whichever user the
	// image runs as.
	stepOutputFileMode = 0o666
)

// StepOutputArchive returns a tar archive to extract at the root of a
// container that creates an empty $CI_STEP_OUTPUT file any user can write.
func StepOutputArchive() ([]byte, error) {
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	now := time.Now()
	dir := path.Base(StepOutputDir) + "/"
	if err := tw.WriteHeader(&tar.Header{Name: dir, Mode: stepOutputDirMode, ModTime: now, Typeflag: tar.TypeDir}); err != nil {
		return nil, err
	}
	if err := tw.WriteHeader(&tar.Header{Name: dir + path.Base(StepOutputPath), Mode: stepOutputFileMode, ModTime: now, Typeflag: tar.TypeReg}); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}

// ReadStepOutputArchive returns the content of the $CI_STEP_OUTPUT file in a
// tar archive copied out of a container. It reads one byte more than a step
// output may have, so a file that is too large is still rejected.
func ReadStepOutputArchive(r io.Reader) ([]byte, error) {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("$%s is not a regular file", types.StepOutputEnv)
		}
		if err != nil {
			return nil, fmt.Errorf("read $%s archive: %w", types.StepOutputEnv, err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		return io.ReadAll(io.LimitReader(tr, types.MaxStepOutputSize+1))
	}
}
