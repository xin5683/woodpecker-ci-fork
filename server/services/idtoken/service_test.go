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

package idtoken

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

type memoryStore struct {
	mu     sync.Mutex
	keys   []*model.IDTokenKey
	nextID int64
	locked bool
}

func (m *memoryStore) IDTokenKeyList() ([]*model.IDTokenKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*model.IDTokenKey, 0, len(m.keys))
	for _, k := range m.keys {
		c := *k
		out = append(out, &c)
	}
	return out, nil
}

func (m *memoryStore) IDTokenKeyCreate(key *model.IDTokenKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	key.ID = m.nextID
	c := *key
	m.keys = append(m.keys, &c)
	return nil
}

func (m *memoryStore) IDTokenKeyDelete(id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys = slices.DeleteFunc(m.keys, func(k *model.IDTokenKey) bool { return k.ID == id })
	return nil
}

func (m *memoryStore) DistributedLockAcquire(string, string, int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locked {
		return false, nil
	}
	m.locked = true
	return true, nil
}

func (m *memoryStore) DistributedLockRelease(string, string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locked = false
	return nil
}

func (m *memoryStore) kids() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	kids := make([]string, 0, len(m.keys))
	for _, k := range m.keys {
		kids = append(kids, k.KID)
	}
	return kids
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestService(t *testing.T, host string, rotation time.Duration) (*Service, *memoryStore, *clock) {
	t.Helper()
	keyBits = 1024
	t.Cleanup(func() { keyBits = 3072 })
	store := &memoryStore{}
	svc := New(store, Config{Host: host, MaxLifetime: 2 * time.Hour, Rotation: rotation, InstanceID: "test"})
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	svc.now = c.now
	return svc, store, c
}

func signingKID(t *testing.T, svc *Service) string {
	t.Helper()
	key, err := svc.signingKey()
	require.NoError(t, err)
	return key.kid
}

func TestMintVerifiesAgainstDiscovery(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()

	svc, _, _ := newTestService(t, srv.URL+"/", 0)
	svc.now = time.Now
	require.NoError(t, svc.Maintain())

	mux.HandleFunc("/oidc/3/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(svc.Discovery(3)))
	})
	mux.HandleFunc("/oidc/3/.well-known/jwks", func(w http.ResponseWriter, _ *http.Request) {
		set, err := svc.JWKS()
		require.NoError(t, err)
		assert.NoError(t, json.NewEncoder(w).Encode(set))
	})

	claims := Claims{Repository: "crowci/crow", Step: "deploy"}
	claims.Subject = "repo:crowci/crow:ref:refs/heads/main"
	raw, err := svc.Mint(3, claims, []string{"sts.amazonaws.com", "other"}, 10*time.Minute)
	require.NoError(t, err)

	ctx := context.Background()
	provider, err := oidc.NewProvider(ctx, srv.URL+"/oidc/3")
	require.NoError(t, err)
	verified, err := provider.Verifier(&oidc.Config{ClientID: "sts.amazonaws.com"}).Verify(ctx, raw)
	require.NoError(t, err)
	assert.Equal(t, "repo:crowci/crow:ref:refs/heads/main", verified.Subject)
	assert.Equal(t, srv.URL+"/oidc/3", verified.Issuer)
	assert.Equal(t, []string{"sts.amazonaws.com", "other"}, verified.Audience)
	assert.WithinDuration(t, time.Now().Add(10*time.Minute), verified.Expiry, 5*time.Second)

	var got map[string]any
	require.NoError(t, verified.Claims(&got))
	assert.Equal(t, "crowci/crow", got["repository"])
	assert.Equal(t, "deploy", got["step"])
	assert.NotEmpty(t, got["jti"])
	assert.NotContains(t, got, "environment")

	// Another forge's issuer does not accept the token.
	_, err = oidc.NewProvider(ctx, srv.URL+"/oidc/4")
	require.Error(t, err)
}

func TestMintNeedsAudienceAndKey(t *testing.T) {
	svc, _, _ := newTestService(t, "https://ci.example.com", 0)
	_, err := svc.Mint(1, Claims{}, []string{"a"}, time.Minute)
	require.ErrorIs(t, err, ErrNoSigningKey)

	require.NoError(t, svc.Maintain())
	_, err = svc.Mint(1, Claims{}, nil, time.Minute)
	require.Error(t, err)
}

func TestLifetime(t *testing.T) {
	svc, _, _ := newTestService(t, "https://ci.example.com", 0)
	assert.Equal(t, 65*time.Minute, svc.Lifetime(60))
	assert.Equal(t, 2*time.Hour, svc.Lifetime(180))
	assert.Equal(t, 2*time.Hour, svc.Lifetime(0))
}

func TestMintCapsLifetime(t *testing.T) {
	svc, _, c := newTestService(t, "https://ci.example.com", 0)
	require.NoError(t, svc.Maintain())
	raw, err := svc.Mint(1, Claims{}, []string{"a"}, 10*time.Hour)
	require.NoError(t, err)

	payload, err := decodeSegment(strings.Split(raw, ".")[1])
	require.NoError(t, err)
	var claims struct {
		Exp int64  `json:"exp"`
		Iat int64  `json:"iat"`
		Nbf int64  `json:"nbf"`
		Iss string `json:"iss"`
	}
	require.NoError(t, json.Unmarshal(payload, &claims))
	assert.Equal(t, c.t.Add(2*time.Hour).Unix(), claims.Exp)
	assert.Equal(t, c.t.Unix(), claims.Iat)
	assert.Equal(t, c.t.Add(-30*time.Second).Unix(), claims.Nbf)
	assert.Equal(t, "https://ci.example.com/oidc/1", claims.Iss)
}

func TestRotationTimeline(t *testing.T) {
	rotation := 30 * 24 * time.Hour
	svc, store, c := newTestService(t, "https://ci.example.com", rotation)

	require.NoError(t, svc.Maintain())
	require.Len(t, store.kids(), 1)
	first := store.kids()[0]
	start := c.t
	set, err := svc.JWKS()
	require.NoError(t, err)
	require.Len(t, set.Keys, 1, "the first key is published at once")

	// Nothing to do before the successor is due.
	c.t = start.Add(rotation - 25*time.Hour)
	require.NoError(t, svc.Maintain())
	assert.Len(t, store.kids(), 1)

	// The successor is published a day before it signs.
	c.t = start.Add(rotation - 24*time.Hour)
	require.NoError(t, svc.Maintain())
	require.Len(t, store.kids(), 2)
	second := store.kids()[1]
	assert.Equal(t, first, signingKID(t, svc))
	set, err = svc.JWKS()
	require.NoError(t, err)
	assert.Len(t, set.Keys, 2)

	// A second run does not publish another successor.
	c.t = c.t.Add(time.Hour)
	require.NoError(t, svc.Maintain())
	assert.Len(t, store.kids(), 2)

	// Once active, the successor signs and the old key stays published.
	c.t = start.Add(rotation)
	assert.Equal(t, second, signingKID(t, svc))
	require.NoError(t, svc.Maintain())
	assert.Len(t, store.kids(), 2)

	// It is dropped once its last token expired.
	c.t = start.Add(rotation + 3*time.Hour + time.Second)
	require.NoError(t, svc.Maintain())
	assert.Equal(t, []string{second}, store.kids())
}

func TestMaintainSkipsWhileLocked(t *testing.T) {
	svc, store, _ := newTestService(t, "https://ci.example.com", 0)
	store.locked = true
	require.NoError(t, svc.Maintain())
	assert.Empty(t, store.kids())
	require.ErrorIs(t, svc.Rotate(false), ErrRotationInProgress)
}

func TestRotate(t *testing.T) {
	svc, store, c := newTestService(t, "https://ci.example.com", 0)
	require.NoError(t, svc.Maintain())
	first := store.kids()[0]

	require.NoError(t, svc.Rotate(false))
	kids := store.kids()
	require.Len(t, kids, 2)
	assert.Equal(t, first, kids[0])
	c.t = c.t.Add(time.Second)
	assert.Equal(t, kids[1], signingKID(t, svc))

	require.NoError(t, svc.Rotate(true))
	kids = store.kids()
	require.Len(t, kids, 1)
	assert.NotContains(t, []string{first}, kids[0])
	assert.Equal(t, kids[0], signingKID(t, svc))
	set, err := svc.JWKS()
	require.NoError(t, err)
	require.Len(t, set.Keys, 1)
	assert.Equal(t, kids[0], set.Keys[0].KeyID)
}

func TestThumbprintIsRFC7638(t *testing.T) {
	// The example key from RFC 7638, section 3.1.
	n := "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"
	payload, err := decodeSegment(n)
	require.NoError(t, err)
	key := &rsaPublicKeyForTest{n: payload, e: 65537}
	assert.Equal(t, "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs", thumbprint(key.public()))
}
