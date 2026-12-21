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

// Package hostcapacity reads the host file, the resource budget a host admin
// defines once per machine for all agents running workloads on it, and turns
// it into the capacity an agent reports to the server.
package hostcapacity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"

	"codefloe.com/crowci/crow/v7/pipeline/backend"
	"codefloe.com/crowci/crow/v7/pipeline/rpc"
)

const (
	unixPath    = "/etc/crow-host.yaml"
	windowsPath = `C:\ProgramData\crow\host.yaml`
	// Default usage ledger directories, see LedgerPath.
	linuxLedgerPath   = "/var/lib/crow-host-ledger"
	darwinLedgerPath  = "/var/db/crow-host-ledger"
	windowsLedgerPath = `C:\ProgramData\crow\ledger`
	// The machine id identifies the host when the host file sets no id.
	machineIDPath = "/etc/machine-id"

	milliPerCPU = 1000
)

// Path returns where the host file lives on a machine of the given OS. It is
// fixed so that every agent on a host reads the same file. On Unix it sits
// directly in /etc rather than in /etc/crow, which agents use for their own
// state and so is often writable by them: whoever can write to a directory
// can replace the files in it.
func Path(goos string) string {
	if goos == "windows" {
		return windowsPath
	}
	return unixPath
}

// LedgerPath returns the default usage ledger directory on a machine of the
// given OS, used when the host file sets none.
func LedgerPath(goos string) string {
	switch goos {
	case "windows":
		return windowsLedgerPath
	case "darwin":
		return darwinLedgerPath
	default:
		return linuxLedgerPath
	}
}

// ReadFunc reads a file on the machine running the workloads. It returns an
// error wrapping fs.ErrNotExist when the file does not exist.
type ReadFunc func(ctx context.Context, path string) ([]byte, error)

// ReadLocal reads a file on the machine running the agent.
func ReadLocal(_ context.Context, path string) ([]byte, error) {
	return os.ReadFile(path)
}

// file is the format of the host file.
type file struct {
	ID            string  `yaml:"id"`
	Mem           string  `yaml:"mem"`
	CPUs          float64 `yaml:"cpus"`
	CPUOvercommit float64 `yaml:"cpu-overcommit"`
	CgroupParent  string  `yaml:"cgroup-parent"`
	Ledger        string  `yaml:"ledger"`
}

// Host is the parsed host file.
type Host struct {
	// ID groups the agents sharing the budget.
	ID string
	// Mem is the memory budget in bytes, zero when unlimited.
	Mem int64
	// MilliCPUs is the CPU budget including the overcommit factor, zero when
	// unlimited.
	MilliCPUs int64
	// CgroupParent is a parent cgroup the host admin set up for all workflow
	// containers, empty when there is none.
	CgroupParent string
	// Ledger is the directory where the agents on the host record what they
	// run, so servers can account for each other's workflows.
	Ledger string
}

// Parse parses the content of a host file. Unknown keys are rejected, so a
// typo cannot silently drop a limit.
func Parse(data []byte) (*Host, error) {
	var f file
	if err := yaml.UnmarshalWithOptions(data, &f, yaml.DisallowUnknownField()); err != nil {
		return nil, fmt.Errorf("parse host file: %w", err)
	}

	mem, err := backend.ParseDockerMemory(f.Mem)
	if err != nil {
		return nil, fmt.Errorf("host file mem: %w", err)
	}
	if f.CPUs < 0 {
		return nil, fmt.Errorf("host file cpus must not be negative, got %v", f.CPUs)
	}
	overcommit := f.CPUOvercommit
	switch {
	case overcommit == 0:
		overcommit = 1
	case overcommit < 1:
		return nil, fmt.Errorf("host file cpu-overcommit must be at least 1, got %v", f.CPUOvercommit)
	}
	if mem == 0 && f.CPUs == 0 {
		return nil, errors.New("host file sets neither mem nor cpus")
	}

	ledger := strings.TrimSpace(f.Ledger)
	if ledger != "" && !strings.HasPrefix(ledger, "/") && !filepath.IsAbs(ledger) {
		return nil, fmt.Errorf("host file ledger must be an absolute path, got %q", ledger)
	}

	return &Host{
		ID:           strings.TrimSpace(f.ID),
		Mem:          mem,
		MilliCPUs:    int64(math.Round(f.CPUs * overcommit * milliPerCPU)),
		CgroupParent: strings.TrimSpace(f.CgroupParent),
		Ledger:       ledger,
	}, nil
}

// Load reads and parses the host file. It returns nil without an error when
// the host has no host file. A host file without an id falls back to the
// machine id, read the same way, so agents running in containers and natively
// on one host end up in the same group.
func Load(ctx context.Context, read ReadFunc, goos string) (*Host, error) {
	data, err := read(ctx, Path(goos))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read host file: %w", err)
	}
	host, err := Parse(data)
	if err != nil {
		return nil, err
	}
	if host.Ledger == "" {
		host.Ledger = LedgerPath(goos)
	}
	if host.ID == "" {
		host.ID = MachineID(ctx, read, goos)
		if host.ID == "" {
			return nil, fmt.Errorf("host file %s sets no id and the host has no machine id, set id", Path(goos))
		}
	}
	return host, nil
}

// MachineID returns the machine id of a Linux host, read the same way as the
// host file, or empty when it has none. Agents report it even without a host
// file, so the server can tell an agent that does not see the host file of
// its machine from one on a machine without a host file.
func MachineID(ctx context.Context, read ReadFunc, goos string) string {
	if goos != "linux" {
		return ""
	}
	data, err := read(ctx, machineIDPath)
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(data))
}

// Workflow is what one workflow of the agent reserves from the host budget.
type Workflow struct {
	Mem       int64
	MilliCPUs int64
}

// Capacity is the capacity the agent reports for a host, the host's machine
// id and the agent's workflow reservation. A nil host reports no group. An
// agent on a host with a budget must reserve something from each limited
// resource, otherwise its workflows could not be accounted for.
func Capacity(host *Host, machine string, workflow Workflow) (rpc.HostCapacity, error) {
	if host == nil {
		return rpc.HostCapacity{Machine: machine}, nil
	}
	if host.Mem > 0 && workflow.Mem <= 0 {
		return rpc.HostCapacity{}, errors.New("the host file limits memory, so the agent needs CROW_WORKFLOW_MEM (or a backend memory limit) to tell what one workflow uses")
	}
	if host.MilliCPUs > 0 && workflow.MilliCPUs <= 0 {
		return rpc.HostCapacity{}, errors.New("the host file limits CPUs, so the agent needs CROW_WORKFLOW_CPUS (or a backend CPU limit) to tell what one workflow uses")
	}
	return rpc.HostCapacity{
		Group:             host.ID,
		Machine:           machine,
		BudgetMem:         host.Mem,
		BudgetMilliCPUs:   host.MilliCPUs,
		WorkflowMem:       workflow.Mem,
		WorkflowMilliCPUs: workflow.MilliCPUs,
	}, nil
}
