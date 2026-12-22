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

// Package idtoken issues the OIDC ID tokens of pipeline steps: it keeps the
// signing keys, rotates them, signs tokens and serves what verifiers need to
// check them, the discovery document and the JWKS. Each forge has its own
// issuer, so the sub claim needs no forge to be unique.
package idtoken

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/oklog/ulid/v2"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/model"
)

const (
	// Algorithm is the signing algorithm of every ID token. Azure federated
	// credentials accept RS256 only.
	Algorithm = "RS256"

	// A new key is published this long before it signs, so verifiers that
	// cache the JWKS know it before the first token arrives.
	publishLead = 24 * time.Hour
	// A key stays published this long after the longest-lived token it
	// signed expired.
	retireGrace = time.Hour
	// The publish lead stays below the rotation period divided by this, so a
	// successor never becomes due before the previous one signs.
	maxLeadFraction = 2
	// The nbf claim is backdated by this, so a verifier whose clock is
	// slightly behind accepts a fresh token.
	clockSkew = 30 * time.Second
	// The token lifetime is the workflow timeout plus this.
	workflowGrace = 5 * time.Minute
	// Keys read from the database are used this long before they are read
	// again, so a rotation on another replica takes effect.
	cacheTTL = time.Minute

	lockName = "id-token-keys"
	lockTTL  = 60
)

// keyBits is the size of the RSA keys; tests use smaller keys.
var keyBits = 3072

// ErrNoSigningKey is returned when no key is active yet.
var ErrNoSigningKey = errors.New("no active ID token signing key")

// ErrRotationInProgress is returned when another server holds the key lock.
var ErrRotationInProgress = errors.New("another server is changing the ID token keys")

// Store is the part of the store the service uses.
type Store interface {
	IDTokenKeyList() ([]*model.IDTokenKey, error)
	IDTokenKeyCreate(key *model.IDTokenKey) error
	IDTokenKeyDelete(id int64) error
	DistributedLockAcquire(lockName string, instanceID string, ttlSeconds int64) (bool, error)
	DistributedLockRelease(lockName string, instanceID string) error
}

// Config configures the service.
type Config struct {
	// Host is the public URL of the Crow server, including its root path.
	Host string
	// MaxLifetime caps the lifetime of a token.
	MaxLifetime time.Duration
	// Rotation is how often a new key replaces the signing key; 0 turns
	// automatic rotation off.
	Rotation time.Duration
	// InstanceID identifies this server to the distributed lock.
	InstanceID string
}

type signingKey struct {
	id         int64
	kid        string
	activeFrom int64
	private    *rsa.PrivateKey
}

// Service issues ID tokens.
type Service struct {
	store Store
	cfg   Config
	now   func() time.Time

	mu       sync.Mutex
	keys     []signingKey
	loadedAt time.Time
}

// New returns the service. Call Maintain once before minting, so a key exists.
func New(store Store, cfg Config) *Service {
	cfg.Host = strings.TrimRight(cfg.Host, "/")
	return &Service{store: store, cfg: cfg, now: time.Now}
}

// Issuer returns the issuer of the tokens of a forge's repositories.
func (s *Service) Issuer(forgeID int64) string {
	return s.cfg.Host + "/oidc/" + strconv.FormatInt(forgeID, 10)
}

// Lifetime returns the lifetime of the tokens of a workflow with the given
// timeout in minutes: the timeout plus a grace period, capped by the server.
func (s *Service) Lifetime(workflowTimeoutMinutes int64) time.Duration {
	if workflowTimeoutMinutes <= 0 {
		return s.cfg.MaxLifetime
	}
	return min(time.Duration(workflowTimeoutMinutes)*time.Minute+workflowGrace, s.cfg.MaxLifetime)
}

// Mint signs a token with the claims for the audience. The registered claims
// other than sub are set here.
func (s *Service) Mint(forgeID int64, claims Claims, audience []string, lifetime time.Duration) (string, error) {
	if len(audience) == 0 {
		return "", errors.New("an ID token needs an audience")
	}
	if lifetime <= 0 || lifetime > s.cfg.MaxLifetime {
		lifetime = s.cfg.MaxLifetime
	}
	key, err := s.signingKey()
	if err != nil {
		return "", err
	}

	now := s.now()
	claims.Issuer = s.Issuer(forgeID)
	claims.Audience = slices.Clone(audience)
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.NotBefore = jwt.NewNumericDate(now.Add(-clockSkew))
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(lifetime))
	claims.ID = ulid.Make().String()

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = key.kid
	return token.SignedString(key.private)
}

// signingKey returns the key that signs now: the newest one already active.
func (s *Service) signingKey() (signingKey, error) {
	keys, err := s.loadKeys(false)
	if err != nil {
		return signingKey{}, err
	}
	now := s.now().Unix()
	for _, key := range slices.Backward(keys) {
		if key.activeFrom <= now {
			return key, nil
		}
	}
	// A key created by another replica may not be cached yet.
	if keys, err = s.loadKeys(true); err != nil {
		return signingKey{}, err
	}
	for _, key := range slices.Backward(keys) {
		if key.activeFrom <= now {
			return key, nil
		}
	}
	return signingKey{}, ErrNoSigningKey
}

// loadKeys returns the keys ordered by activation, read from the store when
// the cached ones are older than cacheTTL or force is set.
func (s *Service) loadKeys(force bool) ([]signingKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && s.keys != nil && s.now().Sub(s.loadedAt) < cacheTTL {
		return s.keys, nil
	}
	stored, err := s.store.IDTokenKeyList()
	if err != nil {
		return nil, fmt.Errorf("load ID token keys: %w", err)
	}
	keys := make([]signingKey, 0, len(stored))
	for _, k := range stored {
		private, err := parsePrivateKey(k.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("ID token key %s: %w", k.KID, err)
		}
		keys = append(keys, signingKey{id: k.ID, kid: k.KID, activeFrom: k.ActiveFrom, private: private})
	}
	slices.SortStableFunc(keys, func(a, b signingKey) int { return cmp.Compare(a.activeFrom, b.activeFrom) })
	s.keys, s.loadedAt = keys, s.now()
	return keys, nil
}

// Maintain creates the first key, publishes a successor when the signing key
// is due for rotation, and drops keys no valid token can be signed with any
// more. It does nothing while another server holds the key lock.
func (s *Service) Maintain() error {
	release, err := s.lock()
	if errors.Is(err, ErrRotationInProgress) {
		return nil
	}
	if err != nil {
		return err
	}
	defer release()

	keys, err := s.loadKeys(true)
	if err != nil {
		return err
	}
	now := s.now()

	if len(keys) == 0 {
		if err := s.createKey(now); err != nil {
			return err
		}
		_, err = s.loadKeys(true)
		return err
	}

	newest := keys[len(keys)-1]
	if s.cfg.Rotation > 0 && newest.activeFrom <= now.Unix() {
		lead := min(publishLead, s.cfg.Rotation/maxLeadFraction)
		due := time.Unix(newest.activeFrom, 0).Add(s.cfg.Rotation - lead)
		if !now.Before(due) {
			if err := s.createKey(now.Add(lead)); err != nil {
				return err
			}
		}
	}

	// A key stops signing when the next one becomes active, and stays
	// published until the last token it signed has expired.
	keep := s.cfg.MaxLifetime + retireGrace
	for i, key := range keys[:len(keys)-1] {
		supersededAt := time.Unix(keys[i+1].activeFrom, 0)
		if supersededAt.After(now) || now.Sub(supersededAt) <= keep {
			continue
		}
		if err := s.store.IDTokenKeyDelete(key.id); err != nil {
			return fmt.Errorf("delete ID token key %s: %w", key.kid, err)
		}
	}

	_, err = s.loadKeys(true)
	return err
}

// Run calls Maintain every interval until the context ends.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Maintain(); err != nil {
				log.Error().Err(err).Msg("could not maintain the ID token signing keys")
			}
		}
	}
}

// Rotate creates a key that signs at once. With revoke it also drops every
// other key from the JWKS, for example after a key leaked. Verifiers that
// cached a dropped key keep accepting its tokens until they fetch the JWKS
// again.
func (s *Service) Rotate(revoke bool) error {
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()

	keys, err := s.loadKeys(true)
	if err != nil {
		return err
	}
	now := s.now()
	// The new key must sort after every existing one, including a successor
	// that is published but not active yet.
	activeFrom := now
	if len(keys) > 0 && keys[len(keys)-1].activeFrom > now.Unix() && !revoke {
		activeFrom = time.Unix(keys[len(keys)-1].activeFrom, 0)
	}
	if err := s.createKey(activeFrom); err != nil {
		return err
	}
	if revoke {
		for _, key := range keys {
			if err := s.store.IDTokenKeyDelete(key.id); err != nil {
				return fmt.Errorf("delete ID token key %s: %w", key.kid, err)
			}
		}
	}
	_, err = s.loadKeys(true)
	return err
}

func (s *Service) lock() (func(), error) {
	acquired, err := s.store.DistributedLockAcquire(lockName, s.cfg.InstanceID, lockTTL)
	if err != nil {
		return nil, fmt.Errorf("acquire ID token key lock: %w", err)
	}
	if !acquired {
		return nil, ErrRotationInProgress
	}
	return func() { _ = s.store.DistributedLockRelease(lockName, s.cfg.InstanceID) }, nil
}

func (s *Service) createKey(activeFrom time.Time) error {
	private, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return fmt.Errorf("generate ID token key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return fmt.Errorf("encode ID token key: %w", err)
	}
	return s.store.IDTokenKeyCreate(&model.IDTokenKey{
		KID:        thumbprint(&private.PublicKey),
		Algorithm:  Algorithm,
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		Created:    s.now().Unix(),
		ActiveFrom: activeFrom.Unix(),
	})
}

func parsePrivateKey(data string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(data))
	if block == nil {
		return nil, errors.New("private key is not PEM encoded")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	private, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("private key is a %T, not RSA", parsed)
	}
	return private, nil
}
