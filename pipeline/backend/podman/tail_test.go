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
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type frame struct {
	stderr bool
	data   string
}

// runMerge feeds frames one at a time, in order, through unbuffered channels
// and returns what mergeTaggedStreams wrote.
// The stdout channel is closed after closeStdoutAfter frames, or with stderr at the end when it is -1.
func runMerge(t *testing.T, frames []frame, closeStdoutAfter int) string {
	t.Helper()

	var buf bytes.Buffer
	stdoutChan := make(chan string)
	stderrChan := make(chan string)
	done := make(chan struct{})

	go func() {
		mergeTaggedStreams(&buf, stdoutChan, stderrChan)
		close(done)
	}()

	stdoutOpen := true
	for i, f := range frames {
		if stdoutOpen && i == closeStdoutAfter {
			close(stdoutChan)
			stdoutOpen = false
		}
		if f.stderr {
			stderrChan <- f.data
		} else {
			stdoutChan <- f.data
		}
	}
	if stdoutOpen {
		close(stdoutChan)
	}
	close(stderrChan)
	<-done

	return buf.String()
}

func TestMergeTaggedStreams(t *testing.T) {
	tests := []struct {
		name             string
		frames           []frame
		closeStdoutAfter int
		want             string
		// anyOrder compares the lines regardless of their order.
		anyOrder bool
	}{
		{
			// Podman ends every complete line with a newline already, so the
			// merge must not add another one, which became an empty log line.
			name: "complete lines get no extra newline",
			frames: []frame{
				{data: "one\n"},
				{stderr: true, data: "two\n"},
				{data: "three\n"},
			},
			closeStdoutAfter: -1,
			want:             "\x01one\n\x02two\n\x01three\n",
		},
		{
			// A long line arrives in several frames, only the last ending in
			// a newline; it must come out as one line with a single tag.
			name: "partial frames are joined into one line",
			frames: []frame{
				{data: "long "},
				{data: "line\n"},
			},
			closeStdoutAfter: -1,
			want:             "\x01long line\n",
		},
		{
			name: "other stream does not land inside a partial line",
			frames: []frame{
				{data: "foo"},
				{stderr: true, data: "err\n"},
				{data: "bar\n"},
			},
			closeStdoutAfter: -1,
			want:             "\x02err\n\x01foobar\n",
		},
		{
			name: "unterminated last line is emitted when its stream ends",
			frames: []frame{
				{data: "no newline"},
				{stderr: true, data: "later\n"},
			},
			closeStdoutAfter: 1,
			want:             "\x01no newline\n\x02later\n",
			// The closed stdout and the stderr frame are ready at once, and
			// select picks either first.
			anyOrder: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runMerge(t, tc.frames, tc.closeStdoutAfter)
			if tc.anyOrder {
				assert.ElementsMatch(t, strings.SplitAfter(tc.want, "\n"), strings.SplitAfter(got, "\n"))
				return
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

type failingWriter struct{ writes int }

func (w *failingWriter) Write(p []byte) (int, error) {
	w.writes++
	return 0, errors.New("reader closed")
}

// TestMergeTaggedStreamsDrainsAfterWriteError checks that the merge keeps
// draining both channels once the reader is gone, so the log stream feeding
// them never blocks, and that it stops writing.
func TestMergeTaggedStreamsDrainsAfterWriteError(t *testing.T) {
	w := &failingWriter{}
	stdoutChan := make(chan string)
	stderrChan := make(chan string)
	done := make(chan struct{})

	go func() {
		mergeTaggedStreams(w, stdoutChan, stderrChan)
		close(done)
	}()

	stdoutChan <- "first\n"
	stdoutChan <- "second\n"
	stderrChan <- "third\n"
	stdoutChan <- "unterminated"
	close(stdoutChan)
	close(stderrChan)
	<-done

	assert.Equal(t, 1, w.writes)
}
