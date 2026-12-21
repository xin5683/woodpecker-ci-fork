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
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTaggedWriter(t *testing.T) {
	tests := []struct {
		name   string
		writes []string
		want   string
	}{
		{
			name:   "single terminated line",
			writes: []string{"hello\n"},
			want:   "\x01hello\n",
		},
		{
			name:   "unterminated line is flushed on close",
			writes: []string{"no newline"},
			want:   "\x01no newline\n",
		},
		{
			name:   "trailing partial after terminated line",
			writes: []string{"first\nsecond"},
			want:   "\x01first\n\x01second\n",
		},
		{
			name:   "partial across multiple writes",
			writes: []string{"par", "tial"},
			want:   "\x01partial\n",
		},
		{
			name:   "line completed by a later write",
			writes: []string{"par", "tial\n"},
			want:   "\x01partial\n",
		},
		{
			name:   "several lines in one write",
			writes: []string{"a\nb\n"},
			want:   "\x01a\n\x01b\n",
		},
		{
			name:   "empty line keeps its tag",
			writes: []string{"\n"},
			want:   "\x01\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tw := NewTaggedWriter(&buf, StdoutTag)
			for _, w := range tc.writes {
				n, err := tw.Write([]byte(w))
				assert.NoError(t, err)
				assert.Equal(t, len(w), n)
			}
			assert.NoError(t, tw.Flush())
			assert.Equal(t, tc.want, buf.String())

			// Flush must be idempotent and not re-emit buffered data
			assert.NoError(t, tw.Flush())
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

// TestTaggedWriterFlushKeepsStreamsApart checks that an unterminated line
// flushed by one stream does not swallow the next line of the other stream
// sharing the same writer.
func TestTaggedWriterFlushKeepsStreamsApart(t *testing.T) {
	var buf bytes.Buffer
	stdout := NewTaggedWriter(&buf, StdoutTag)
	stderr := NewTaggedWriter(&buf, StderrTag)

	_, _ = stdout.Write([]byte("out"))
	_, _ = stderr.Write([]byte("err"))
	assert.NoError(t, stdout.Flush())
	assert.NoError(t, stderr.Flush())

	assert.Equal(t, "\x01out\n\x02err\n", buf.String())
}
