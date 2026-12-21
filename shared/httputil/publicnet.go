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

package httputil

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

// ErrPrivateAddress is returned when a connection to an address that is not
// public is refused.
var ErrPrivateAddress = errors.New("the endpoint is not a public address")

// cgnat is the shared address space of carrier-grade NAT, 100.64.0.0/10,
// which also holds VPN and tailnet addresses.
var _, cgnat, _ = net.ParseCIDR("100.64.0.0/10")

// IsPublicIP reports whether ip is routable on the internet.
func IsPublicIP(ip net.IP) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !cgnat.Contains(ip)
}

// PublicOnlyTransport dials only public addresses. The check runs on the
// address actually dialed, after name resolution, so a name that resolves to
// an internal address, now or after a rebinding, is refused. It ignores
// proxies from the environment, which would hide the dialed address.
func PublicOnlyTransport(timeout time.Duration) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: timeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || !IsPublicIP(ip) {
				return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
			}
			return nil
		},
	}
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		transport = &http.Transport{}
	}
	transport = transport.Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	return transport
}
