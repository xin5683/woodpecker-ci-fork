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

package pipeline

import (
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/pipeline/backend/dummy"
	backend "codefloe.com/crowci/crow/v7/pipeline/backend/types"
)

func TestParseStepOutput(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    map[string]string
		wantErr string
	}{
		{name: "empty", data: "", want: map[string]string{}},
		{
			name: "values",
			data: "tag=1.2.3\n\nurl=https://example.com/?a=b\r\nempty=\n",
			want: map[string]string{"tag": "1.2.3", "url": "https://example.com/?a=b", "empty": ""},
		},
		{name: "last value wins", data: "a=1\na=2\n", want: map[string]string{"a": "2"}},
		{
			name: "multi-line value",
			data: "notes<<EOF\nline one\nline=two\nEOF\nnext=1\n",
			want: map[string]string{"notes": "line one\nline=two", "next": "1"},
		},
		{name: "equals before heredoc marker", data: "a=b<<c\n", want: map[string]string{"a": "b<<c"}},
		{name: "unclosed multi-line value", data: "notes<<EOF\nline\n", wantErr: "not closed"},
		{name: "missing delimiter", data: "notes<<\n", wantErr: "missing delimiter"},
		{name: "no separator", data: "just text\n", wantErr: "line 1"},
		{name: "invalid key", data: "my.key=1\n", wantErr: "not a valid output key"},
		{name: "too large", data: "a=" + strings.Repeat("x", backend.MaxStepOutputSize), wantErr: "larger than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseStepOutput([]byte(tt.data))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func outputSpec(producer, consumer *backend.Step) *backend.Config {
	return &backend.Config{Stages: []*backend.Stage{
		{Steps: []*backend.Step{producer}},
		{Steps: []*backend.Step{consumer}},
	}}
}

func TestRunPassesStepOutputs(t *testing.T) {
	producer := graphStep("version")
	producer.CollectOutputs = true
	producer.Environment[dummy.EnvKeyStepOutput] = `tag=1.2.3\nnotes<<EOF\na\nb\nEOF`
	consumer := graphStep("publish", "version")
	consumer.Type = backend.StepTypePlugin
	consumer.OutputRefs = map[string]backend.StepOutputRef{
		"PLUGIN_TAGS":  {Step: "version", Key: "tag"},
		"PLUGIN_NOTES": {Step: "version", Key: "notes"},
	}

	require.NoError(t, runWithin(t, New(outputSpec(producer, consumer), WithBackend(dummy.New()), WithTracer(noopTracer()))))
	assert.Equal(t, "1.2.3", consumer.Environment["PLUGIN_TAGS"])
	assert.Equal(t, "a\nb", consumer.Environment["PLUGIN_NOTES"])
	assert.NotEmpty(t, producer.Environment[backend.StepOutputEnv])
}

func TestRunFailsOnMissingStepOutput(t *testing.T) {
	tests := []struct {
		name     string
		producer func(*backend.Step)
		wantErr  string
	}{
		{
			name:    "key not written",
			wantErr: `did not write "tag"`,
		},
		{
			name:     "producer failed",
			producer: func(s *backend.Step) { s.Environment[dummy.EnvKeyStepExitCode] = "1"; s.Failure = "ignore" },
			wantErr:  "did not run or did not succeed",
		},
		{
			name:     "invalid output file",
			producer: func(s *backend.Step) { s.Environment[dummy.EnvKeyStepOutput] = "garbage" },
			wantErr:  "expected `key=value`",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			producer := graphStep("version")
			producer.CollectOutputs = true
			if tt.producer != nil {
				tt.producer(producer)
			}
			consumer := graphStep("publish", "version")
			consumer.OutputRefs = map[string]backend.StepOutputRef{"TAG": {Step: "version", Key: "tag"}}

			err := runWithin(t, New(outputSpec(producer, consumer), WithBackend(dummy.New()), WithTracer(noopTracer())))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// A backend that cannot collect outputs fails the step that has to provide
// them, instead of running a consumer without its values.
func TestRunFailsWithoutStepOutputSupport(t *testing.T) {
	producer := graphStep("version")
	producer.CollectOutputs = true
	consumer := graphStep("publish", "version")
	consumer.OutputRefs = map[string]backend.StepOutputRef{"TAG": {Step: "version", Key: "tag"}}

	eng := &nopBackend{}
	err := runWithin(t, New(outputSpec(producer, consumer), WithBackend(eng), WithTracer(noopTracer())))
	require.ErrorContains(t, err, "does not support step outputs")
	assert.Empty(t, eng.startedSteps())
}

// A step that exited successfully but whose outputs cannot be read is reported
// as failed, not as passed with the workflow failing for no visible reason.
func TestRunReportsStepOutputErrorOnProducer(t *testing.T) {
	producer := graphStep("version")
	producer.CollectOutputs = true
	producer.Environment[dummy.EnvKeyStepOutput] = "garbage"
	consumer := graphStep("publish", "version")
	consumer.OutputRefs = map[string]backend.StepOutputRef{"TAG": {Step: "version", Key: "tag"}}

	var mu sync.Mutex
	var final *backend.State
	tracer := TraceFunc(func(s *State) error {
		mu.Lock()
		defer mu.Unlock()
		if s.Pipeline.Step.Name == "version" && s.Process != nil && s.Process.Exited {
			final = s.Process
		}
		return nil
	})

	err := runWithin(t, New(outputSpec(producer, consumer), WithBackend(dummy.New()), WithTracer(tracer)))
	require.Error(t, err)
	require.NotNil(t, final)
	assert.NotZero(t, final.ExitCode)
	require.ErrorContains(t, final.Error, "expected `key=value`")
}
