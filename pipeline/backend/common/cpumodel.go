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
	"bufio"
	"io"
	"strings"
	"sync"
)

// CPUModel returns the model name of the CPU of the machine the agent process
// runs on, such as "AMD EPYC 7763 64-Core Processor", for backends whose
// workloads run on that same machine. It is empty when the model cannot be
// read. The result is read once and cached.
var CPUModel = sync.OnceValue(cpuModel)

// EngineCPUModel returns CPUModel when host, the address of a container
// engine, is a local socket or named pipe, so the engine's workloads run on
// the agent's own CPU. It is empty for a remote engine, whose CPU the agent
// cannot read.
func EngineCPUModel(host string) string {
	if strings.HasPrefix(host, "unix://") || strings.HasPrefix(host, "npipe://") {
		return CPUModel()
	}
	return ""
}

// armCPUParts names the ARM cores Linux reports only by implementer and part
// number, keyed by "implementer:part" as /proc/cpuinfo writes them.
var armCPUParts = map[string]string{
	"0x41:0xd03": "ARM Cortex-A53",
	"0x41:0xd05": "ARM Cortex-A55",
	"0x41:0xd07": "ARM Cortex-A57",
	"0x41:0xd08": "ARM Cortex-A72",
	"0x41:0xd0b": "ARM Cortex-A76",
	"0x41:0xd0c": "ARM Neoverse-N1",
	"0x41:0xd40": "ARM Neoverse-V1",
	"0x41:0xd49": "ARM Neoverse-N2",
	"0x41:0xd4f": "ARM Neoverse-V2",
	"0x41:0xd8e": "ARM Neoverse-N3",
	"0x41:0xd84": "ARM Neoverse-V3",
	"0x50:0x000": "Ampere eMAG",
	"0xc0:0xac3": "AmpereOne",
	"0xc0:0xac4": "AmpereOne",
	"0x61:0x022": "Apple M1",
	"0x61:0x023": "Apple M1",
	"0x61:0x032": "Apple M2",
	"0x61:0x033": "Apple M2",
}

// parseCPUInfo reads the CPU model from the contents of /proc/cpuinfo. It
// takes the "model name" of the first processor, as x86 kernels write it,
// and otherwise names an ARM core from its implementer and part number.
func parseCPUInfo(r io.Reader) string {
	var modelName, implementer, part string
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case key == "model name" && modelName == "":
			modelName = value
		case key == "CPU implementer" && implementer == "":
			implementer = value
		case key == "CPU part" && part == "":
			part = value
		}
	}
	// Some ARM kernels write a generic "ARMv8 Processor rev 1 (v8l)" as the
	// model name, which says less than the core name.
	if modelName != "" && !strings.HasPrefix(modelName, "ARMv") {
		return cleanCPUModel(modelName)
	}
	if name, ok := armCPUParts[strings.ToLower(implementer)+":"+strings.ToLower(part)]; ok {
		return name
	}
	return cleanCPUModel(modelName)
}

// cleanCPUModel collapses the runs of spaces some CPUs pad their brand string with.
func cleanCPUModel(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
