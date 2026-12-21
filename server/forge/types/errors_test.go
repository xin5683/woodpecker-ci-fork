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

package types

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

func TestIsUnreachable(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	requestError := func(err error) error {
		return &url.Error{Op: "Get", URL: "https://forge.example/api/v1/orgs/acme/members/machine", Err: err}
	}

	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{name: "no error", err: nil, want: false},
		{name: "refused connection", err: requestError(refused), want: true},
		{name: "unknown host", err: requestError(&net.DNSError{Err: "no such host", Name: "forge.example", IsNotFound: true}), want: true},
		{name: "broken connection", err: requestError(errors.New("EOF")), want: true},
		{name: "deadline of the request", err: requestError(context.DeadlineExceeded), want: true},
		{name: "refused connection wrapped by a driver", err: fmt.Errorf("failed to check repository access: %w", requestError(refused)), want: true},
		{name: "refused connection outside an HTTP request", err: refused, want: true},
		{name: "refused connection while refreshing the token", err: &ErrTokenRefreshFailed{Err: requestError(refused)}, want: true},
		{name: "caller that gave up", err: requestError(context.Canceled), want: false},
		{name: "address that does not parse", err: &url.Error{Op: "parse", URL: "https://forge.example/%zz", Err: url.EscapeError("%zz")}, want: false},
		{name: "error status of the forge", err: errors.New("unexpected Status: 401"), want: false},
		{
			name: "token the forge refuses to refresh inside the request",
			err:  requestError(&oauth2.RetrieveError{Response: &http.Response{StatusCode: http.StatusBadRequest}, ErrorCode: "invalid_grant"}),
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsUnreachable(tc.err))
		})
	}
}
