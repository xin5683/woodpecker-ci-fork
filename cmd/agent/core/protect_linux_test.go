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

package core

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

const protectHelperEnv = "TEST_PROTECT_PROCESS_HELPER"

// TestProtectProcessHelper is the process TestProtectProcess inspects. The
// attribute applies to a whole process, so the test must not set its own.
func TestProtectProcessHelper(t *testing.T) {
	if os.Getenv(protectHelperEnv) == "" {
		t.Skip("only runs as a child of TestProtectProcess")
	}
	require.NoError(t, protectProcess())
	dumpable, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	require.NoError(t, err)

	// Cleanup of the local backend finds a step's processes by reading their
	// environment, so a child must stay readable.
	child := exec.Command("cat", "/proc/self/environ")
	environ, err := child.Output()
	require.NoError(t, err)
	require.Contains(t, string(environ), protectHelperEnv)

	fmt.Fprintf(os.Stdout, "dumpable=%d\n", dumpable)
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestProtectProcess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestProtectProcessHelper$")
	cmd.Env = append(os.Environ(), protectHelperEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})

	line, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "dumpable=0\n", line)

	if os.Geteuid() == 0 {
		// Root may read the environment of any process.
		return
	}
	_, err = os.ReadFile(fmt.Sprintf("/proc/%d/environ", cmd.Process.Pid))
	assert.ErrorIs(t, err, os.ErrPermission)
}
