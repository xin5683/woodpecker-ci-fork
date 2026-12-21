// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package instances

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const (
	forgesPerPage = 50
	// MaxForgePages bounds the listing against a misbehaving server.
	maxForgePages = 20
	maxBodyBytes  = 4 << 20
)

// DetectForgeHosts asks the Crow server which forges it serves and returns
// their host names. The forge list is public, so no token is needed.
func DetectForgeHosts(ctx context.Context, client *http.Client, serverURL string) ([]string, error) {
	base := strings.TrimRight(serverURL, "/") + "/api/v1/forges"
	var hosts []string
	for page := 1; page <= maxForgePages; page++ {
		forges, err := fetchForges(ctx, client, fmt.Sprintf("%s?page=%d&perPage=%d", base, page, forgesPerPage))
		if err != nil {
			return nil, err
		}
		for _, f := range forges {
			// The public OAuth host comes first: when it is set, the forge URL
			// is usually an internal address no git remote points at.
			for _, raw := range []string{f.OAuthHost, f.URL} {
				u, err := url.Parse(raw)
				if raw == "" || err != nil || u.Hostname() == "" {
					continue
				}
				host := strings.ToLower(u.Hostname())
				if !slices.Contains(hosts, host) {
					hosts = append(hosts, host)
				}
			}
		}
		if len(forges) < forgesPerPage {
			break
		}
	}
	return hosts, nil
}

type forge struct {
	URL       string `json:"url"`
	OAuthHost string `json:"oauth_host"`
}

func fetchForges(ctx context.Context, client *http.Client, u string) ([]forge, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list forges: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list forges: server returned %s", resp.Status)
	}
	var forges []forge
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&forges); err != nil {
		return nil, fmt.Errorf("list forges: decode response: %w", err)
	}
	return forges, nil
}
