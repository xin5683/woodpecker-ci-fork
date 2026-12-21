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

// Package notifywebhook sends pipeline outcomes to notification webhooks,
// such as Discord, Slack, ntfy, Gotify or a receiver of Crow's own JSON.
package notifywebhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"codefloe.com/crowci/crow/v7/server/applink"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/shared/httputil"
)

const (
	// SignatureHeader carries the HMAC-SHA256 of a crow payload as
	// "sha256=<hex>", computed over "<timestamp>.<body>".
	SignatureHeader = "X-Crow-Signature"
	// TimestampHeader carries the Unix time the signature was made at.
	TimestampHeader = "X-Crow-Timestamp"
	// EventHeader carries the payload's event: pipeline or test.
	EventHeader = "X-Crow-Event"

	defaultTimeout   = 10 * time.Second
	defaultAttempts  = 3
	defaultRetryWait = time.Second
	responseErrorLen = 200
	// Reading at most drainLimit bytes of a successful response lets the
	// connection be reused without reading an endless body.
	drainLimit = 64 << 10
)

// ErrNotAllowed is returned for a URL whose host resolves to an address that
// is not public and is not in the allowed hosts.
var ErrNotAllowed = errors.New("the webhook host is not a public address; an administrator can allow it with CROW_WEBHOOK_NOTIFY_ALLOWED_HOSTS")

// Config configures a Sender.
type Config struct {
	// ServerHost is the public URL of the Crow server, used for links.
	ServerHost string
	// AppLinkBase wraps pipeline links in that forwarding page; empty leaves
	// them unwrapped. See package applink.
	AppLinkBase string
	// AllowedHosts are host names, or IP addresses, that may resolve to
	// addresses that are not public.
	AllowedHosts []string
	// Timeout bounds one attempt; zero uses 10 s.
	Timeout time.Duration
	// Attempts is the number of tries for a temporary failure; zero uses 3.
	Attempts int
	// RetryWait is the wait before the first retry, doubled for each one
	// after it; zero uses 1 s.
	RetryWait time.Duration
}

// Sender delivers messages to notification webhooks.
type Sender struct {
	serverHost   string
	appLinkBase  string
	allowedHosts []string
	attempts     int
	retryWait    time.Duration
	public       *http.Client
	allowed      *http.Client
	lookupHost   func(ctx context.Context, host string) ([]string, error)
}

// New creates a Sender.
func New(cfg Config) *Sender {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	attempts := cfg.Attempts
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	retryWait := cfg.RetryWait
	if retryWait <= 0 {
		retryWait = defaultRetryWait
	}
	allowedHosts := make([]string, 0, len(cfg.AllowedHosts))
	for _, h := range cfg.AllowedHosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			allowedHosts = append(allowedHosts, h)
		}
	}
	// a redirect is not followed: it could lead to another host, and chat
	// services answer a valid webhook without one
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	allowedTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		allowedTransport = &http.Transport{}
	}
	return &Sender{
		serverHost:   strings.TrimRight(cfg.ServerHost, "/"),
		appLinkBase:  cfg.AppLinkBase,
		allowedHosts: allowedHosts,
		attempts:     attempts,
		retryWait:    retryWait,
		public: httputil.WithUserAgent(&http.Client{
			Timeout:       timeout,
			Transport:     httputil.PublicOnlyTransport(timeout),
			CheckRedirect: noRedirect,
		}),
		allowed: httputil.WithUserAgent(&http.Client{
			Timeout:       timeout,
			Transport:     allowedTransport.Clone(),
			CheckRedirect: noRedirect,
		}),
		lookupHost: net.DefaultResolver.LookupHost,
	}
}

// PipelineLink returns the page of a pipeline in the Crow UI.
func (s *Sender) PipelineLink(repo *model.Repo, pipeline *model.Pipeline) string {
	return applink.Wrap(s.appLinkBase, fmt.Sprintf("%s/repos/%d/pipeline/%d", s.serverHost, repo.ID, pipeline.Number))
}

func (s *Sender) isAllowedHost(host string) bool {
	return slices.Contains(s.allowedHosts, strings.ToLower(host))
}

// CheckURL tells early whether a webhook URL can be delivered to: it must be
// valid, and its host must be allowed or resolve to public addresses only.
// Delivery checks the address actually dialed again.
func (s *Sender) CheckURL(ctx context.Context, raw string) error {
	u, err := model.ParseNotifyWebhookURL(raw)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if s.isAllowedHost(host) {
		return nil
	}
	addrs := []string{host}
	if net.ParseIP(host) == nil {
		if addrs, err = s.lookupHost(ctx, host); err != nil {
			return fmt.Errorf("cannot resolve the webhook host %s: %w", host, err)
		}
	}
	for _, addr := range addrs {
		if ip := net.ParseIP(addr); ip == nil || !httputil.IsPublicIP(ip) {
			return ErrNotAllowed
		}
	}
	return nil
}

// Send renders a message in the webhook's format and posts it, retrying a
// temporary failure. It returns the HTTP status of the last response, or 0
// when none arrived.
func (s *Sender) Send(ctx context.Context, hook *model.NotifyWebhook, msg *Message) (int, error) {
	if msg.Link == "" {
		msg.Link = s.PipelineLink(msg.Repo, msg.Pipeline)
	}
	req, err := render(hook.Format, msg)
	if err != nil {
		return 0, err
	}
	u, err := model.ParseNotifyWebhookURL(hook.URL)
	if err != nil {
		return 0, err
	}
	client := s.public
	if s.isAllowedHost(u.Hostname()) {
		client = s.allowed
	}
	if hook.Format == model.NotifyWebhookFormatCrow {
		event := "pipeline"
		if msg.Label == LabelTest {
			event = LabelTest
		}
		req.headers.Set(EventHeader, event)
		if hook.Secret != "" {
			ts := strconv.FormatInt(time.Now().Unix(), 10)
			req.headers.Set(TimestampHeader, ts)
			req.headers.Set(SignatureHeader, Sign(hook.Secret, ts, req.body))
		}
	}

	wait := s.retryWait
	var status int
	for attempt := 1; ; attempt++ {
		var retry bool
		status, retry, err = s.post(ctx, client, hook.URL, req)
		if err == nil || !retry || attempt >= s.attempts {
			return status, err
		}
		select {
		case <-ctx.Done():
			return status, err
		case <-time.After(wait):
		}
		wait *= 2
	}
}

// post sends one request and reports whether a failure is worth retrying.
func (s *Sender) post(ctx context.Context, client *http.Client, url string, req *request) (int, bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(req.body))
	if err != nil {
		return 0, false, err
	}
	httpReq.Header = req.headers.Clone()
	httpReq.Header.Set("Content-Type", req.contentType)

	resp, err := client.Do(httpReq)
	if err != nil {
		if errors.Is(err, httputil.ErrPrivateAddress) {
			return 0, false, ErrNotAllowed
		}
		// the error names the URL, which holds the webhook's credential
		var urlErr interface{ Unwrap() error }
		if errors.As(err, &urlErr) && urlErr.Unwrap() != nil {
			err = urlErr.Unwrap()
		}
		return 0, ctx.Err() == nil, fmt.Errorf("delivery failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
		return resp.StatusCode, false, nil
	}
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, responseErrorLen))
	err = fmt.Errorf("the webhook answered %s", resp.Status)
	if text := strings.TrimSpace(strings.ToValidUTF8(string(snippet), "")); text != "" {
		err = fmt.Errorf("%w: %s", err, text)
	}
	retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
	return resp.StatusCode, retry, err
}

// Sign returns the signature header value of a crow payload.
func Sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// headerValue encodes a value with non-ASCII characters for a header.
func headerValue(s string) string {
	return mime.QEncoding.Encode("utf-8", s)
}
