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

package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"codefloe.com/crowci/crow/v7/agent/hostcapacity"
	"codefloe.com/crowci/crow/v7/pipeline/backend"
	"codefloe.com/crowci/crow/v7/pipeline/backend/types"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
)

const (
	// The agent re-reads the host file this often.
	hostFileInterval = 30 * time.Second
	// CPUs are reported to the server in milli CPUs.
	millicoresPerCore = 1000
	// Engines read the host file only on Linux machines.
	engineOS = "linux"
)

// workflowReservation returns what one workflow of the agent reserves from the
// host budget: the workflow-mem and workflow-cpus flags, falling back to the
// backend's per-container (Docker) or per-VM (Tart, Hyper-V) limits.
func workflowReservation(c *cli.Command, backendName string, limitMem, limitCPUQuota int64) (hostcapacity.Workflow, error) {
	var defaultMem, defaultMilliCPUs int64
	switch backendName {
	case "docker":
		defaultMem = limitMem
		defaultMilliCPUs = limitCPUQuota * millicoresPerCore / microsecondsPerCore
	case "tart", "hyperv":
		mem, err := backend.ParseDockerMemory(c.String("backend-" + backendName + "-memory"))
		if err != nil {
			return hostcapacity.Workflow{}, fmt.Errorf("backend-%s-memory: %w", backendName, err)
		}
		defaultMem = mem
		defaultMilliCPUs = int64(c.Int("backend-"+backendName+"-cpu")) * millicoresPerCore
	}

	w := hostcapacity.Workflow{Mem: defaultMem, MilliCPUs: defaultMilliCPUs}
	if s := c.String("workflow-mem"); s != "" {
		mem, err := backend.ParseDockerMemory(s)
		if err != nil {
			return hostcapacity.Workflow{}, fmt.Errorf("workflow-mem: %w", err)
		}
		w.Mem = mem
	}
	if s := c.String("workflow-cpus"); s != "" {
		quota, err := backend.ParseDockerCPUQuota(s)
		if err != nil {
			return hostcapacity.Workflow{}, fmt.Errorf("workflow-cpus: %w", err)
		}
		w.MilliCPUs = quota * millicoresPerCore / microsecondsPerCore
	}
	return w, nil
}

// hostFile is how the agent reads the host file, the OS of the machine it is
// read from, and whether it goes through the backend's engine.
type hostFile struct {
	read      hostcapacity.ReadFunc
	goos      string
	viaEngine bool
}

// pickHostFile is how run picks the host file reader; tests replace it so they
// do not depend on the machine running them.
var pickHostFile = hostFileReader

// hostFileReader picks how to read the host file. Backends whose workloads run
// on another machine than the agent process sees, such as a container engine,
// read it through the engine.
func hostFileReader(ctx context.Context, engine types.Backend) hostFile {
	if reader, ok := engine.(types.HostFileReader); ok {
		// Only engines on Linux can read host files, so probe once rather than
		// on every read.
		_, err := reader.ReadHostFile(ctx, hostcapacity.Path(engineOS))
		if !errors.Is(err, errors.ErrUnsupported) {
			return hostFile{read: reader.ReadHostFile, goos: engineOS, viaEngine: true}
		}
		log.Debug().Err(err).Msg("backend cannot read the host file, reading it locally")
	}
	return hostFile{read: hostcapacity.ReadLocal, goos: runtime.GOOS}
}

// hostCapacityState holds the capacity the agent reports and applies changes
// of the host file and of the usage ledger to it.
type hostCapacityState struct {
	workflow hostcapacity.Workflow
	machine  string
	// machineName is the host's hostname as the backend sees it.
	machineName string
	engine      types.Backend
	client      rpc.Peer

	// changed is signaled when what other agents on the host run changed, so
	// the agent reports it to the server right away.
	changed chan struct{}

	mu       sync.Mutex
	host     *hostcapacity.Host
	base     rpc.HostCapacity
	instance string
	usage    []rpc.HostUsage
	current  atomic.Pointer[rpc.HostCapacity]
}

// apply turns a host into the reported capacity, places workflow containers
// under the host's parent cgroup and hands the capacity to the client for the
// next health report. On error nothing changes.
func (s *hostCapacityState) apply(host *hostcapacity.Host) error {
	capacity, err := hostcapacity.Capacity(host, s.machine, s.workflow)
	if err != nil {
		return err
	}
	capacity.MachineName = s.machineName

	var cgroupParent string
	if host != nil {
		cgroupParent = host.CgroupParent
	}
	if setter, ok := s.engine.(types.CgroupParentSetter); ok {
		setter.SetCgroupParent(cgroupParent)
	} else if cgroupParent != "" {
		log.Warn().Str("cgroup_parent", cgroupParent).Str("backend", s.engine.Name()).
			Msg("the host file sets a cgroup parent, but this backend cannot use one")
	}

	s.mu.Lock()
	s.host = host
	s.base = capacity
	if host == nil {
		s.usage = nil
	}
	s.publishLocked()
	s.mu.Unlock()

	if capacity.Group == "" {
		log.Info().Msg("no host file, the agent is scheduled on its own")
		return nil
	}
	if (host.Mem > 0 && s.workflow.Mem > host.Mem) || (host.MilliCPUs > 0 && s.workflow.MilliCPUs > host.MilliCPUs) {
		log.Warn().Msg("one workflow reserves more than the whole host budget, so it only runs while the host is otherwise idle")
	}
	log.Info().
		Str("host_group", capacity.Group).
		Str("budget_mem", formatBytes(capacity.BudgetMem)).
		Str("budget_cpus", formatMilliCPUs(capacity.BudgetMilliCPUs)).
		Str("workflow_mem", formatBytes(capacity.WorkflowMem)).
		Str("workflow_cpus", formatMilliCPUs(capacity.WorkflowMilliCPUs)).
		Str("cgroup_parent", cgroupParent).
		Str("ledger", host.Ledger).
		Msg("sharing the host budget with the other agents on this host")
	return nil
}

// setInstance sets the agent's name in the usage ledger, known once the
// server gave the agent its id.
func (s *hostCapacityState) setInstance(instance string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instance = instance
	s.publishLocked()
}

// setUsage sets what the other agents on the host run, from the ledger.
func (s *hostCapacityState) setUsage(usage []rpc.HostUsage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Equal(s.usage, usage) {
		return
	}
	s.usage = usage
	s.publishLocked()
	if s.changed != nil {
		select {
		case s.changed <- struct{}{}:
		default: // a report is already pending
		}
	}
}

// snapshot returns the current host, nil without a host file, the reported
// capacity and the agent's ledger instance.
func (s *hostCapacityState) snapshot() (*hostcapacity.Host, rpc.HostCapacity, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.host, s.base, s.instance
}

func (s *hostCapacityState) publishLocked() {
	capacity := s.base
	capacity.Instance = s.instance
	capacity.Usage = slices.Clone(s.usage)
	s.current.Store(&capacity)
	s.client.SetHostCapacity(capacity)
}

// get returns the capacity to report on (re-)registration.
func (s *hostCapacityState) get() *rpc.HostCapacity {
	return s.current.Load()
}

const (
	// The agent records what it runs and reads the other entries this often.
	// A change is reported to the server right away, so agents of different
	// servers see each other's new workflows within about two intervals.
	hostLedgerInterval = 5 * time.Second
	// An unchanged entry is still rewritten this often, so readers can tell a
	// live agent from one that died without clearing its entry.
	hostLedgerRewrite = time.Minute
	// A held workflow claims room again after hostLedgerRetryMin plus up to
	// hostLedgerRetryJitter, so agents that backed off at the same moment do
	// not collide again.
	hostLedgerRetryMin    = 2 * time.Second
	hostLedgerRetryJitter = 3 * time.Second
)

// hostLedgerRetry returns a jittered wait before claiming room again.
func hostLedgerRetry() time.Duration {
	return hostLedgerRetryMin + rand.N(hostLedgerRetryJitter)
}

// hostLedger keeps the agent's entry in the host's usage ledger current and
// reports the other agents' entries, so the server can account for workflows
// that agents of other Crow servers run on the host. It is also the agent's
// host gate: servers only learn about each other's workflows through those
// reports, so two servers can hand out work for the same room at the same
// moment, and the gate holds a workflow until the ledger shows room for it.
type hostLedger struct {
	state *hostCapacityState
	store hostcapacity.LedgerStore
	now   func() time.Time
	// retry returns how long to wait before claiming room again.
	retry func() time.Duration

	// mu serializes ledger updates, so a claim's write and read see a
	// consistent own entry. acquired counts the workflows holding room.
	mu       sync.Mutex
	acquired int

	written        hostcapacity.LedgerEntry
	writtenAt      time.Time
	writtenName    string
	writtenDir     string
	warnedNotExist bool
}

// run updates the ledger every hostLedgerInterval until ctx is done, then
// clears the agent's entry.
func (l *hostLedger) run(ctx context.Context) {
	ticker := time.NewTicker(hostLedgerInterval)
	defer ticker.Stop()
	for {
		l.tick(ctx)
		select {
		case <-ctx.Done():
			l.mu.Lock()
			l.clear(context.WithoutCancel(ctx))
			l.mu.Unlock()
			return
		case <-ticker.C:
		}
	}
}

// tick writes the agent's entry when it changed or is due, and reads the
// entries of the others.
func (l *hostLedger) tick(ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.syncLocked(ctx, false)
}

// syncLocked writes the agent's entry when it changed, is due or force is
// set, reads the other entries and returns them, or reports false when the
// ledger could not be used.
func (l *hostLedger) syncLocked(ctx context.Context, force bool) (others []rpc.HostUsage, ok bool) {
	host, capacity, instance := l.state.snapshot()
	if host == nil || instance == "" {
		l.clear(ctx)
		return nil, false
	}
	name := hostcapacity.EntryName(instance)
	if l.writtenName != "" && (l.writtenName != name || l.writtenDir != host.Ledger) {
		// The agent got a new id or the ledger moved: clear the old entry.
		l.clear(ctx)
	}

	now := l.now()
	n := int64(l.acquired)
	entry := hostcapacity.LedgerEntry{
		Group:     capacity.Group,
		Machine:   capacity.Machine,
		Workflows: n,
		Mem:       n * capacity.WorkflowMem,
		MilliCPUs: n * capacity.WorkflowMilliCPUs,
	}
	stamped := entry
	stamped.Updated = now.Unix()
	if force || entry != l.written || l.writtenName != name || now.Sub(l.writtenAt) >= hostLedgerRewrite {
		if err := l.write(ctx, host.Ledger, name, stamped); err != nil {
			l.report(err)
			return nil, false
		}
		l.written, l.writtenAt, l.writtenName, l.writtenDir = entry, now, name, host.Ledger
	}

	entries, err := l.store.ReadLedger(ctx, host.Ledger)
	if err != nil {
		l.report(err)
		l.state.setUsage(nil)
		return nil, false
	}
	l.warnedNotExist = false
	others = hostcapacity.Others(entries, instance, capacity.Group, capacity.Machine, now)
	l.state.setUsage(others)
	return others, true
}

// Acquire holds a workflow until the host has room for it, see
// agent.HostGate. It books the workflow in the ledger first and then reads
// everyone's entries, and backs off when the host is over its budget. Of two
// agents claiming the last room at once, the later reader sees the other's
// claim, so they cannot both proceed; they may both back off and retry. When
// the ledger cannot be used the workflow is let through, since the server
// still keeps the agents it knows within the budget.
func (l *hostLedger) Acquire(ctx context.Context) (func(), error) {
	waiting := false
	for {
		if l.tryClaim(ctx) {
			if waiting {
				log.Info().Msg("the host has room again, starting the workflow")
			}
			return l.releaseOnce(), nil //nolint:contextcheck // the room is given back after the workflow's context is gone
		}
		if !waiting {
			waiting = true
			log.Info().Msg("the host is at its budget with workflows of other agents, holding the workflow until there is room")
		}
		select {
		case <-ctx.Done():
			return func() {}, context.Cause(ctx)
		case <-time.After(l.retry()):
		}
	}
}

// Claim books an already running workflow without waiting, see
// agent.HostGate.
func (l *hostLedger) Claim() func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.acquired++
	l.syncLocked(context.Background(), true)
	return l.releaseOnce()
}

// tryClaim books one more workflow and keeps it when the host has room.
func (l *hostLedger) tryClaim(ctx context.Context) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.acquired++
	others, ok := l.syncLocked(ctx, true)
	if !ok {
		return true
	}
	host, capacity, _ := l.state.snapshot()
	var mem, cpu, workflows int64
	for _, u := range others {
		mem += u.Mem
		cpu += u.MilliCPUs
		workflows += u.Workflows
	}
	// A workflow larger than the whole budget runs alone, as on the server.
	if workflows == 0 && l.acquired == 1 {
		return true
	}
	mine := int64(l.acquired)
	if (host.Mem > 0 && mem+mine*capacity.WorkflowMem > host.Mem) ||
		(host.MilliCPUs > 0 && cpu+mine*capacity.WorkflowMilliCPUs > host.MilliCPUs) {
		l.acquired--
		l.syncLocked(ctx, true)
		return false
	}
	return true
}

// releaseOnce returns a function giving one workflow's room back.
func (l *hostLedger) releaseOnce() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.acquired--
			l.syncLocked(context.Background(), true)
		})
	}
}

// clear empties the agent's last entry, so its workflows stop counting at
// once rather than when the entry goes stale.
func (l *hostLedger) clear(ctx context.Context) {
	if l.writtenName == "" {
		return
	}
	entry := hostcapacity.LedgerEntry{Group: l.written.Group, Machine: l.written.Machine, Updated: l.now().Unix()}
	if err := l.write(ctx, l.writtenDir, l.writtenName, entry); err != nil {
		log.Warn().Err(err).Msg("could not clear the agent's entry in the host's usage ledger")
	}
	l.written, l.writtenName, l.writtenDir = hostcapacity.LedgerEntry{}, "", ""
	l.state.setUsage(nil)
}

func (l *hostLedger) write(ctx context.Context, dir, name string, entry hostcapacity.LedgerEntry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return l.store.WriteLedger(ctx, dir, name, data)
}

// report logs a ledger error. A missing ledger directory is logged once until
// it appears, since it is a setup step the host admin may not have done.
func (l *hostLedger) report(err error) {
	if errors.Is(err, fs.ErrNotExist) {
		if !l.warnedNotExist {
			l.warnedNotExist = true
			log.Warn().Err(err).Msg("the host's usage ledger directory does not exist, so workflows that agents of other Crow servers run on this host are not accounted for")
		}
		return
	}
	log.Error().Err(err).Msg("could not update the host's usage ledger")
}

// ledgerStore picks how to reach the usage ledger: through the engine when the
// host file is read through it, directly otherwise.
func ledgerStore(engine types.Backend, file hostFile) hostcapacity.LedgerStore {
	if ledger, ok := engine.(types.HostLedger); ok && file.viaEngine {
		return ledger
	}
	return hostcapacity.LocalLedger{}
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "unlimited"
	}
	return humanize.IBytes(uint64(b))
}

func formatMilliCPUs(m int64) string {
	if m <= 0 {
		return "unlimited"
	}
	return fmt.Sprintf("%.2f", float64(m)/millicoresPerCore)
}
