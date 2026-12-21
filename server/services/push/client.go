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

package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"codefloe.com/crowci/crow/v7/version"
)

const (
	// KindApproval is a push about an approval gate that waits for a decision.
	KindApproval = "approval"
	// KindFailure is a push about a watched pipeline that failed.
	KindFailure = "failure"
)

// A request to the relay times out after sendTimeout and is retried once
// after retryWait. At most drainLimit bytes of an answer are read, so the
// connection can be reused.
const (
	sendTimeout = 5 * time.Second
	retryWait   = 500 * time.Millisecond
	drainLimit  = 4 << 10
)

// ErrDeviceGone is returned when the relay answers 410: the device token is
// no longer valid and the device should be removed.
var ErrDeviceGone = errors.New("push relay: device token is no longer valid")

// Payload is the body of POST /v1/push on the relay.
type Payload struct {
	DeviceToken string `json:"device_token"`
	Platform    string `json:"platform"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	URL         string `json:"url"`
	CollapseID  string `json:"collapse_id"`
}

// Client posts payloads to a push relay.
type Client struct {
	endpoint  string
	http      *http.Client
	userAgent string
	retryWait time.Duration
}

// NewClient returns a client for the relay at baseURL, for example https://push.crowci.com.
func NewClient(baseURL string) *Client {
	return &Client{
		endpoint:  strings.TrimRight(baseURL, "/") + "/v1/push",
		http:      &http.Client{Timeout: sendTimeout},
		userAgent: "crow/" + version.String(),
		retryWait: retryWait,
	}
}

// Send posts one payload. A 5xx answer or a network error is retried once.
// It returns ErrDeviceGone for a 410 answer.
func (c *Client) Send(ctx context.Context, p *Payload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	status, err := c.post(ctx, body)
	if err != nil || status >= http.StatusInternalServerError {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.retryWait):
		}
		status, err = c.post(ctx, body)
	}
	switch {
	case err != nil:
		return err
	case status == http.StatusGone:
		return ErrDeviceGone
	case status < 200 || status > 299:
		return fmt.Errorf("push relay answered %d", status)
	}
	return nil
}

func (c *Client) post(ctx context.Context, body []byte) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
	return resp.StatusCode, nil
}
