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

package credentials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"codefloe.com/crowci/crow/v7/server/model"
)

const (
	// A cached credential is reused only while it stays valid this much
	// longer than asked.
	refreshMargin = 5 * time.Minute
	// A credential minted this recently is reused even when it cannot cover
	// the asked validity, because a fresh one would not last longer.
	freshWindow = 5 * time.Minute
	// One call to a cloud provider may take at most this long.
	mintTimeout = 30 * time.Second
)

// cacheEntry is a cached credential and when it was minted.
type cacheEntry struct {
	cred     Credential
	mintedAt time.Time
}

// Minter hands out registry credentials.
type Minter interface {
	// Credential returns a credential valid for at least minValidity when the
	// provider allows it.
	Credential(ctx context.Context, reg *model.Registry, minValidity time.Duration) (Credential, error)
	// Verify mints a credential to check the registry's settings.
	Verify(ctx context.Context, reg *model.Registry) error
}

// Service mints registry credentials through its providers and keeps each in
// memory until shortly before it expires. Credentials are never stored.
type Service struct {
	providers map[model.RegistryType]Provider
	now       func() time.Time

	mu      sync.Mutex
	entries map[string]cacheEntry
	group   singleflight.Group
}

// New returns a Service with the given providers.
func New(providers ...Provider) *Service {
	s := &Service{
		providers: make(map[model.RegistryType]Provider, len(providers)),
		now:       time.Now,
		entries:   map[string]cacheEntry{},
	}
	for _, p := range providers {
		s.providers[p.Type()] = p
	}
	return s
}

// NewDefault returns a Service with the Amazon ECR, Google Artifact Registry
// and Azure Container Registry providers.
func NewDefault() *Service {
	return New(NewECR(), NewGAR(), NewACR())
}

// Credential returns a credential for the registry that stays valid for at
// least minValidity when the provider allows it. A cached credential is reused
// while it does, or while it is only a few minutes old; otherwise a fresh one
// is minted. When the provider's tokens live shorter than minValidity, the
// freshest token is returned, and workflows share it for a few minutes.
func (s *Service) Credential(ctx context.Context, reg *model.Registry, minValidity time.Duration) (Credential, error) {
	key, err := cacheKey(reg)
	if err != nil {
		return Credential{}, err
	}

	if cred, ok := s.cached(key, minValidity); ok {
		return cred, nil
	}

	// Concurrent workflows for the same registry share one mint. A fresh
	// credential is the best there is, so it is used even when the provider's
	// lifetime is shorter than asked.
	v, err, _ := s.group.Do(key, func() (any, error) {
		// A mint that finished while this caller was on its way here counts.
		if cred, ok := s.cached(key, minValidity); ok {
			return cred, nil
		}
		cred, err := s.mint(ctx, reg)
		if err != nil {
			return Credential{}, err
		}
		s.store(key, cred)
		return cred, nil
	})
	if err != nil {
		return Credential{}, err
	}
	cred, ok := v.(Credential)
	if !ok {
		return Credential{}, fmt.Errorf("unexpected credential type %T", v)
	}
	return cred, nil
}

// Verify mints a credential to check that the registry's settings work. The
// credential is cached, which helps the next workflow when the registry is
// already stored; a new registry has no ID yet, so its entry is not reused.
func (s *Service) Verify(ctx context.Context, reg *model.Registry) error {
	key, err := cacheKey(reg)
	if err != nil {
		return err
	}
	cred, err := s.mint(ctx, reg)
	if err != nil {
		return err
	}
	s.store(key, cred)
	return nil
}

func (s *Service) mint(ctx context.Context, reg *model.Registry) (Credential, error) {
	provider, ok := s.providers[reg.EffectiveType()]
	if !ok {
		return Credential{}, fmt.Errorf("%w: %s", ErrProviderNotSupported, reg.EffectiveType())
	}
	// A mint shared by several workflows must not fail because the first
	// caller gave up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mintTimeout)
	defer cancel()
	cred, err := provider.Mint(ctx, reg, NewStaticAuth(reg.Password))
	if err != nil {
		return Credential{}, err
	}
	if cred.Username == "" || cred.Password == "" {
		return Credential{}, fmt.Errorf("%s returned an empty credential", reg.EffectiveType())
	}
	return cred, nil
}

// cached returns the cached credential for key if it stays valid long enough,
// or if it was minted so recently that a new one would not last longer.
func (s *Service) cached(key string, minValidity time.Duration) (Credential, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]
	if !ok {
		return Credential{}, false
	}
	now := s.now()
	remaining := entry.cred.ExpiresAt.Sub(now)
	if remaining >= minValidity+refreshMargin {
		return entry.cred, true
	}
	if now.Sub(entry.mintedAt) <= freshWindow && remaining > refreshMargin {
		return entry.cred, true
	}
	return Credential{}, false
}

func (s *Service) store(key string, cred Credential) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.entries {
		if !e.cred.ExpiresAt.After(now) {
			delete(s.entries, k)
		}
	}
	s.entries[key] = cacheEntry{cred: cred, mintedAt: now}
}

// cacheKey identifies a registry together with everything a credential
// depends on, so an edited registry never gets a credential of its old
// settings.
func cacheKey(reg *model.Registry) (string, error) {
	cfg, err := json.Marshal(reg.ProviderConfig)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, part := range []string{
		fmt.Sprint(reg.ID), reg.Address, string(reg.EffectiveType()), string(cfg), reg.Password,
	} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
