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
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

type fakeProvider struct {
	lifetime time.Duration
	now      func() time.Time
	mints    atomic.Int64
	gate     chan struct{}
	err      error
	secrets  []string
	mu       sync.Mutex
}

func (f *fakeProvider) Type() model.RegistryType { return model.RegistryTypeAWSECR }

func (f *fakeProvider) Mint(_ context.Context, _ *model.Registry, auth AuthSource) (Credential, error) {
	if f.gate != nil {
		<-f.gate
	}
	n := f.mints.Add(1)
	f.mu.Lock()
	f.secrets = append(f.secrets, auth.Secret())
	f.mu.Unlock()
	if f.err != nil {
		return Credential{}, f.err
	}
	return Credential{Username: "AWS", Password: fmt.Sprintf("token-%d", n), ExpiresAt: f.now().Add(f.lifetime)}, nil
}

func newTestService(p *fakeProvider) (*Service, *time.Time) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := New(p)
	s.now = func() time.Time { return now }
	p.now = s.now
	return s, &now
}

func ecrRegistry() *model.Registry {
	return &model.Registry{
		ID:             7,
		Type:           model.RegistryTypeAWSECR,
		Address:        "123456789012.dkr.ecr.eu-central-1.amazonaws.com",
		Password:       "secret",
		ProviderConfig: model.RegistryProviderConfig{AccessKeyID: "AKIA"},
	}
}

func TestServiceReusesCredentialWhileValid(t *testing.T) {
	p := &fakeProvider{lifetime: 12 * time.Hour}
	s, now := newTestService(p)
	reg := ecrRegistry()

	first, err := s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-1", first.Password)
	assert.Equal(t, []string{"secret"}, p.secrets, "the stored secret is the auth source")

	*now = now.Add(10 * time.Hour)
	second, err := s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-1", second.Password, "two hours left covers one hour plus the margin")

	*now = now.Add(time.Hour)
	third, err := s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-2", third.Password, "one hour left does not cover one hour plus the margin")
}

func TestServiceUsesFreshTokenWhenLifetimeIsShort(t *testing.T) {
	p := &fakeProvider{lifetime: time.Hour}
	s, _ := newTestService(p)

	cred, err := s.Credential(context.Background(), ecrRegistry(), 3*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-1", cred.Password)

	cred, err = s.Credential(context.Background(), ecrRegistry(), 3*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-1", cred.Password, "a token minted moments ago is shared")
}

func TestServiceSharesShortTokensForAFewMinutes(t *testing.T) {
	// Google tokens last one hour, as long as the default pipeline timeout.
	p := &fakeProvider{lifetime: time.Hour}
	s, now := newTestService(p)

	for range 3 {
		cred, err := s.Credential(context.Background(), ecrRegistry(), time.Hour)
		require.NoError(t, err)
		assert.Equal(t, "token-1", cred.Password)
	}
	assert.Equal(t, int64(1), p.mints.Load(), "queued workflows do not mint one token each")

	*now = now.Add(freshWindow + time.Second)
	cred, err := s.Credential(context.Background(), ecrRegistry(), time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-2", cred.Password, "an older token that cannot cover the timeout is replaced")
}

func TestServiceKeysOnSettings(t *testing.T) {
	p := &fakeProvider{lifetime: 12 * time.Hour}
	s, _ := newTestService(p)
	reg := ecrRegistry()

	_, err := s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)

	reg.Password = "rotated"
	cred, err := s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-2", cred.Password, "a changed secret gets its own credential")

	reg.ProviderConfig.RoleARN = "arn:aws:iam::123456789012:role/other"
	cred, err = s.Credential(context.Background(), reg, time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-3", cred.Password, "changed settings get their own credential")
}

func TestServiceSharesConcurrentMints(t *testing.T) {
	p := &fakeProvider{lifetime: 12 * time.Hour, gate: make(chan struct{})}
	s, _ := newTestService(p)

	const workers = 8
	var wg sync.WaitGroup
	results := make([]Credential, workers)
	for i := range workers {
		wg.Go(func() {
			cred, err := s.Credential(context.Background(), ecrRegistry(), time.Hour)
			assert.NoError(t, err)
			results[i] = cred
		})
	}
	// Callers that reach the mint late find its credential in the cache.
	time.Sleep(20 * time.Millisecond)
	close(p.gate)
	wg.Wait()

	assert.Equal(t, int64(1), p.mints.Load())
	for _, cred := range results {
		assert.Equal(t, "token-1", cred.Password)
	}
}

func TestServiceErrors(t *testing.T) {
	boom := errors.New("access denied")
	p := &fakeProvider{lifetime: time.Hour, err: boom}
	s, _ := newTestService(p)

	_, err := s.Credential(context.Background(), ecrRegistry(), time.Hour)
	assert.ErrorIs(t, err, boom)
	assert.ErrorIs(t, s.Verify(context.Background(), ecrRegistry()), boom)

	reg := ecrRegistry()
	reg.Type = model.RegistryTypeAzureACR
	_, err = s.Credential(context.Background(), reg, time.Hour)
	assert.ErrorIs(t, err, ErrProviderNotSupported)
}

func TestServiceVerifyCaches(t *testing.T) {
	p := &fakeProvider{lifetime: 12 * time.Hour}
	s, _ := newTestService(p)

	require.NoError(t, s.Verify(context.Background(), ecrRegistry()))
	cred, err := s.Credential(context.Background(), ecrRegistry(), time.Hour)
	require.NoError(t, err)
	assert.Equal(t, "token-1", cred.Password)
	assert.Equal(t, int64(1), p.mints.Load())
}

func TestStaticAuthHasNoIDToken(t *testing.T) {
	_, err := NewStaticAuth("s").IDToken(context.Background(), "sts.amazonaws.com")
	assert.ErrorIs(t, err, ErrIDTokenUnavailable)
}
