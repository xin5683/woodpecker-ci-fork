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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseCPUInfo(t *testing.T) {
	tests := []struct {
		name    string
		cpuinfo string
		want    string
	}{
		{
			name: "x86 model name of the first processor",
			cpuinfo: "processor\t: 0\nvendor_id\t: AuthenticAMD\nmodel name\t: AMD EPYC 7763 64-Core Processor\n\n" +
				"processor\t: 1\nmodel name\t: other\n",
			want: "AMD EPYC 7763 64-Core Processor",
		},
		{
			name:    "padded brand string",
			cpuinfo: "model name\t:   Intel(R) Xeon(R)   CPU E5-2680 v4 @ 2.40GHz  \n",
			want:    "Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz",
		},
		{
			name:    "ARM core by part number",
			cpuinfo: "processor\t: 0\nBogoMIPS\t: 243.75\nCPU implementer\t: 0x41\nCPU architecture: 8\nCPU part\t: 0xd0c\n",
			want:    "ARM Neoverse-N1",
		},
		{
			name:    "generic ARM model name loses to the part number",
			cpuinfo: "model name\t: ARMv8 Processor rev 1 (v8l)\nCPU implementer\t: 0x41\nCPU part\t: 0xd08\n",
			want:    "ARM Cortex-A72",
		},
		{
			name:    "unknown ARM part keeps the generic model name",
			cpuinfo: "model name\t: ARMv8 Processor rev 1 (v8l)\nCPU implementer\t: 0x41\nCPU part\t: 0xfff\n",
			want:    "ARMv8 Processor rev 1 (v8l)",
		},
		{
			name:    "nothing known",
			cpuinfo: "processor\t: 0\nCPU implementer\t: 0x99\nCPU part\t: 0x001\n",
			want:    "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, parseCPUInfo(strings.NewReader(tt.cpuinfo)))
		})
	}
}
