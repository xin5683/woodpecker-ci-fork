// Copyright 2026 Crow CI Authors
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

package hostcapacity

import (
	"context"
	"reflect"
	"time"

	"github.com/rs/zerolog/log"
)

// Watcher re-reads the host file periodically and on demand, so a host admin
// can change the budget without restarting agents.
type Watcher struct {
	Read     ReadFunc
	GOOS     string
	Interval time.Duration
	// Reload triggers an immediate re-read, for example on SIGHUP.
	Reload <-chan struct{}
	// OnChange is called with the new host, nil when the file was removed. It
	// is not called while the file cannot be read or parsed: the agent keeps
	// the last good budget rather than dropping its limits.
	OnChange func(*Host)
}

// Run watches the host file until ctx is done, starting from the host the
// agent started with.
func (w *Watcher) Run(ctx context.Context, current *Host) {
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.Reload:
			log.Info().Msg("reloading the host file")
		}
		host, err := Load(ctx, w.Read, w.GOOS)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Error().Err(err).Msg("cannot load the host file, keeping the previous host capacity")
			continue
		}
		if reflect.DeepEqual(host, current) {
			continue
		}
		current = host
		w.OnChange(host)
	}
}
