// Copyright 2022 Woodpecker Authors
// Copyright 2018 Drone.IO Inc.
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

package types

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
)

var ErrNotImplemented = errors.New("not implemented")

type ErrIgnoreEvent struct {
	Event  string
	Reason string
}

func (err *ErrIgnoreEvent) Error() string {
	return fmt.Sprintf("explicit ignored event '%s', reason: %s", err.Event, err.Reason)
}

func (*ErrIgnoreEvent) Is(target error) bool {
	_, ok := target.(*ErrIgnoreEvent)
	return ok
}

type ErrConfigNotFound struct {
	Configs []string
}

func (m *ErrConfigNotFound) Error() string {
	return fmt.Sprintf("configs not found: %s", strings.Join(m.Configs, ", "))
}

func (*ErrConfigNotFound) Is(target error) bool {
	_, ok := target.(*ErrConfigNotFound)
	return ok
}

// ErrTokenRefreshFailed indicates a token refresh operation failed.
// This error should trigger re-authentication rather than a generic 500.
type ErrTokenRefreshFailed struct {
	Err error
}

func (e *ErrTokenRefreshFailed) Error() string {
	return fmt.Sprintf("token refresh failed: %v", e.Err)
}

func (e *ErrTokenRefreshFailed) Unwrap() error {
	return e.Err
}

func (*ErrTokenRefreshFailed) Is(target error) bool {
	_, ok := target.(*ErrTokenRefreshFailed)
	return ok
}

// ErrStatusRefused wraps the answer of a forge that does not let the user set
// a commit status, because the user cannot write to the repository or cannot
// see it.
type ErrStatusRefused struct {
	Err error
}

func (e *ErrStatusRefused) Error() string {
	return fmt.Sprintf("commit status refused: %v", e.Err)
}

func (e *ErrStatusRefused) Unwrap() error {
	return e.Err
}

func (*ErrStatusRefused) Is(target error) bool {
	_, ok := target.(*ErrStatusRefused)
	return ok
}

// IsUnreachable reports whether err means that the forge did not answer: the
// request failed before a response arrived, because the connection was
// refused, timed out or broke. An answer with an error status is not
// unreachable, and neither is a token that the forge refused to refresh. Both
// mean that the forge said no, which waiting does not cure.
func IsUnreachable(err error) bool {
	// A caller that gave up says nothing about the forge.
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	// An OAuth transport refreshes the token inside the request, so a refusal
	// of the token endpoint arrives wrapped in the error of that request.
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		return false
	}
	// An address that does not parse never left this server.
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Op == "parse" {
		return false
	}
	// Every failure of an HTTP request without a response is a *url.Error,
	// which is a net.Error, and so is an expired deadline.
	var netErr net.Error
	return errors.As(err, &netErr)
}
