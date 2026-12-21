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
	"io"
)

// Stream tags that prefix each line of a merged log stream, so the log writer
// knows which stream a line came from.
const (
	StdoutTag byte = '\x01'
	StderrTag byte = '\x02'
)

// TaggedWriter wraps an io.Writer and prepends each line with a tag byte to
// indicate the stream type (stdout or stderr).
// It holds back data until a newline arrives, so a line that reaches it in
// several writes still goes out as one tagged line, and lines from another
// stream sharing the same underlying writer never land in the middle of it.
type TaggedWriter struct {
	w      io.Writer
	tag    byte
	buffer []byte
}

// NewTaggedWriter returns a TaggedWriter that writes lines tagged with tag to w.
func NewTaggedWriter(w io.Writer, tag byte) *TaggedWriter {
	return &TaggedWriter{w: w, tag: tag}
}

func (tw *TaggedWriter) Write(p []byte) (n int, err error) {
	// Accumulate data in buffer
	tw.buffer = append(tw.buffer, p...)

	// Process complete lines
	written := 0
	for {
		idx := bytes.IndexByte(tw.buffer, '\n')
		if idx == -1 {
			break // No complete line yet
		}

		// Extract line including newline
		line := tw.buffer[:idx+1]
		tw.buffer = tw.buffer[idx+1:]

		// Prepend tag byte and write
		tagged := make([]byte, len(line)+1)
		tagged[0] = tw.tag
		copy(tagged[1:], line)

		_, err := tw.w.Write(tagged)
		if err != nil {
			return written, err
		}
		written += len(line)
	}

	return len(p), nil
}

// Flush writes any buffered data that was not terminated by a newline. It must
// be called once the underlying stream is closed to avoid dropping the final
// unterminated log line.
// The line is written with a newline, so that a line the other stream writes
// afterwards to the same underlying writer starts on a line of its own. The log
// writer strips that newline again.
func (tw *TaggedWriter) Flush() error {
	if len(tw.buffer) == 0 {
		return nil
	}

	tagged := make([]byte, len(tw.buffer)+2) // +1 for tag, +1 for newline
	tagged[0] = tw.tag
	copy(tagged[1:], tw.buffer)
	tagged[len(tagged)-1] = '\n'
	tw.buffer = nil

	_, err := tw.w.Write(tagged)
	return err
}
