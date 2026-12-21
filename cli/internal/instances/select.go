// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package instances

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

// RemoteLister lists the git remotes of the working directory.
type RemoteLister interface {
	Remotes(ctx context.Context) ([]crowmcp.Remote, error)
}

// Selection is the server picked for a command.
type Selection struct {
	// Instance carries its stored token, if any.
	Instance crowmcp.Instance
	// Remote is the first git remote of the working directory whose host the
	// instance serves; nil if there is none.
	Remote *crowmcp.Remote
	// Reason says how the instance was picked, for debug logs.
	Reason string
}

// IsURL reports whether a --server value is a URL rather than a server name.
func IsURL(server string) bool {
	return strings.Contains(server, "://")
}

// Select picks the instance for a command. The server argument is the --server value,
// either a configured name or a URL. Without one, the instance serving the
// working directory's git remotes wins, then the default, then the only
// configured instance.
//
// It returns nil without an error when the store cannot decide: server is a
// URL that is not configured, or no instances are configured at all. The
// caller then uses --server and --token as given.
func (s *Store) Select(ctx context.Context, server string, rl RemoteLister) (*Selection, error) {
	remotes := lazyRemotes(ctx, rl)

	pick := func(inst crowmcp.Instance, reason string) *Selection {
		return &Selection{
			Instance: s.Resolved(inst),
			Remote:   matchRemote(inst, remotes()),
			Reason:   reason,
		}
	}

	switch {
	case server != "" && IsURL(server):
		if inst, ok := s.ByURL(server); ok {
			return pick(inst, "--server url"), nil
		}
		return nil, nil
	case server != "":
		inst, ok := s.Get(server)
		if !ok {
			return nil, unknownError(server, s.Names())
		}
		return pick(inst, "--server name"), nil
	case len(s.Instances) == 0:
		return nil, nil
	}

	for _, rem := range crowmcp.OrderRemotes(remotes()) {
		for _, inst := range s.Instances {
			if servesHost(inst, rem.Host) {
				return pick(inst, fmt.Sprintf("git remote %s (%s)", rem.Name, rem.Host)), nil
			}
		}
	}
	if inst, ok := s.Default(); ok {
		return pick(inst, "default server"), nil
	}
	if len(s.Instances) == 1 {
		return pick(s.Instances[0], "only configured server"), nil
	}

	var hosts []string
	for _, rem := range remotes() {
		hosts = append(hosts, rem.Host)
	}
	where := "no git checkout here"
	if len(hosts) > 0 {
		slices.Sort(hosts)
		where = "no server serves the git remotes here (" + strings.Join(slices.Compact(hosts), ", ") + ")"
	}
	return nil, fmt.Errorf("cannot pick a server: %s and none is the default; pass --server <name> or run `crow server set-default <name>` (configured: %s)",
		where, strings.Join(s.Names(), ", "))
}

func lazyRemotes(ctx context.Context, rl RemoteLister) func() []crowmcp.Remote {
	return sync.OnceValue(func() []crowmcp.Remote {
		if rl == nil {
			return nil
		}
		remotes, err := rl.Remotes(ctx)
		if err != nil {
			return nil
		}
		return remotes
	})
}

func servesHost(inst crowmcp.Instance, host string) bool {
	return slices.ContainsFunc(inst.ForgeHosts, func(fh string) bool { return strings.EqualFold(fh, host) })
}

func matchRemote(inst crowmcp.Instance, remotes []crowmcp.Remote) *crowmcp.Remote {
	for _, rem := range crowmcp.OrderRemotes(remotes) {
		if servesHost(inst, rem.Host) {
			return &rem
		}
	}
	return nil
}

var (
	activeMu sync.Mutex
	active   *Selection
)

// SetActive records the selection of the running command, so repository
// lookups can use the git remote it matched.
func SetActive(sel *Selection) {
	activeMu.Lock()
	defer activeMu.Unlock()
	active = sel
}

// Active returns the selection recorded by SetActive, or nil.
func Active() *Selection {
	activeMu.Lock()
	defer activeMu.Unlock()
	return active
}
