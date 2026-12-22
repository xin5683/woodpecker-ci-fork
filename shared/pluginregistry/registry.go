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

package pluginregistry

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"
)

// Delays between attempts while the first load of the index fails.
const (
	firstRetryDelay = 30 * time.Second
	maxRetryDelay   = 10 * time.Minute
	retryBackoff    = 2
)

// Registry keeps the latest index from a source and refreshes it on a timer.
// Until the first load succeeds it knows no plugins, so lookups find nothing
// and pipelines are linted without manifests.
type Registry struct {
	source string
	client *http.Client
	index  atomic.Pointer[Index]

	// retryDelay is the first delay after a failed first load; tests shorten it.
	retryDelay time.Duration
}

// NewRegistry returns a registry that loads its index from source, an http(s)
// URL or a local file.
func NewRegistry(source string, client *http.Client) *Registry {
	return &Registry{source: source, client: client, retryDelay: firstRetryDelay}
}

// Index returns the last index loaded, or nil before the first load.
func (r *Registry) Index() *Index {
	if r == nil {
		return nil
	}
	return r.index.Load()
}

// Manifest returns the manifest of an image from the last index loaded.
func (r *Registry) Manifest(image string) *Manifest {
	return r.Index().Manifest(image)
}

// Refresh loads the index once. On failure the previous index stays in use.
func (r *Registry) Refresh(ctx context.Context) error {
	idx, err := LoadIndex(ctx, r.client, r.source)
	if err != nil {
		return err
	}
	for _, problem := range idx.Problems {
		log.Warn().Str("source", r.source).Msg("plugin index: " + problem)
	}
	r.index.Store(idx)
	return nil
}

// Run loads the index until ctx ends. While the first load fails it retries
// with a growing delay, up to the interval. After that it reloads every
// interval; an interval of zero or less loads the index once.
func (r *Registry) Run(ctx context.Context, interval time.Duration) {
	delay := r.retryDelay
	for {
		err := r.Refresh(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Warn().Err(err).Msg("could not load the plugin index")
		} else {
			log.Debug().Int("plugins", len(r.Index().Plugins)).Msg("plugin index loaded")
		}

		wait := interval
		if r.Index() == nil {
			// Nothing loaded yet: retry soon instead of linting without
			// manifests for a whole interval.
			wait = delay
			if interval > 0 {
				wait = min(wait, interval)
			}
			delay = min(retryBackoff*delay, maxRetryDelay)
		} else if interval <= 0 {
			return
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
