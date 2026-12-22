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

import "golang.org/x/sys/unix"

// protectProcess stops other processes of the agent's user from reading its
// environment and memory through /proc or ptrace. Both hold the agent secret,
// and steps of the local backend run as the same user. It also disables core
// dumps of the agent. Steps are unaffected, as the kernel resets the attribute
// on exec. Root and CAP_SYS_PTRACE bypass it.
func protectProcess() error {
	return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
}
