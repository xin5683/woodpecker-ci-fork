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

package docker

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"

	"github.com/containerd/errdefs"
	"github.com/containerd/errdefs/pkg/errhttp"
	"github.com/moby/moby/api/types/jsonstream"
)

func retryablePullError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errdefs.IsUnauthorized(err) || errdefs.IsPermissionDenied(err) || errdefs.IsNotFound(err) || errdefs.IsInvalidArgument(err) {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, permanent := range []string{"unauthorized", "authentication required", "access denied", "denied:", "manifest unknown", "name unknown", "not found", "invalid reference", "x509:", "certificate verify failed", "no space left on device"} {
		if strings.Contains(message, permanent) {
			return false
		}
	}
	var streamError *jsonstream.Error
	if errors.As(err, &streamError) && streamError.Code != 0 {
		return streamError.Code == 429 || (streamError.Code >= 500 && streamError.Code < 600)
	}
	if errdefs.IsResourceExhausted(err) {
		return true
	}
	// Moby's Is method exposes the HTTP status classification; Unwrap returns
	// the underlying error instead. Match all 5xx, including 502 and 504.
	for status := 500; status < 600; status++ {
		if errors.Is(err, errhttp.ToNative(status)) {
			return true
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return true
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	// Registry errors are often flattened into a JSON message by the daemon.
	for _, transient := range []string{"unexpected eof", "connection reset by peer", "connection refused", "connection timed out", "i/o timeout", "tls handshake timeout", "temporary failure in name resolution", "too many requests", "toomanyrequests", "500 internal server error", "502 bad gateway", "503 service unavailable", "504 gateway timeout"} {
		if strings.Contains(message, transient) {
			return true
		}
	}
	// The daemon can flatten io.EOF into a plain "EOF" message.
	return message == "eof"
}
