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

// Package applink wraps links to the Crow UI in a forwarding page that opens
// them in the Crow mobile app, and in the browser everywhere else.
package applink

import (
	"net/url"
	"strings"
)

// DefaultBase is the forwarding page on crowci.com.
const DefaultBase = "https://crowci.com/o/"

// Wrap returns link inside the forwarding page at base, as base#u=<link>.
// The link goes in the URL fragment, which browsers never send to the host
// of the forwarding page. With an empty base, or a link that is not an
// absolute http or https URL, Wrap returns link unchanged.
func Wrap(base, link string) string {
	if base == "" {
		return link
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return link
	}
	return strings.TrimRight(base, "#") + "#u=" + url.QueryEscape(link)
}
