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
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
)

// JWK is the public part of a signing key.
type JWK struct {
	KeyType   string `json:"kty"`
	KeyID     string `json:"kid"`
	Use       string `json:"use"`
	Algorithm string `json:"alg"`
	Modulus   string `json:"n"`
	Exponent  string `json:"e"`
}

// JWKS is a JSON Web Key Set.
type JWKS struct {
	Keys []JWK `json:"keys"`
}

// Discovery is the OpenID Provider metadata of an issuer.
type Discovery struct {
	Issuer                           string   `json:"issuer"`
	JWKSURI                          string   `json:"jwks_uri"`
	ResponseTypesSupported           []string `json:"response_types_supported"`
	SubjectTypesSupported            []string `json:"subject_types_supported"`
	IDTokenSigningAlgValuesSupported []string `json:"id_token_signing_alg_values_supported"`
	ScopesSupported                  []string `json:"scopes_supported"`
	ClaimsSupported                  []string `json:"claims_supported"`
}

// JWKS returns every published key: the signing key, a successor that does
// not sign yet, and retired keys whose tokens may still be valid.
func (s *Service) JWKS() (*JWKS, error) {
	keys, err := s.loadKeys(false)
	if err != nil {
		return nil, err
	}
	set := &JWKS{Keys: make([]JWK, 0, len(keys))}
	for _, key := range keys {
		set.Keys = append(set.Keys, publicJWK(key.kid, &key.private.PublicKey))
	}
	return set, nil
}

// Discovery returns the discovery document of a forge's issuer.
func (s *Service) Discovery(forgeID int64) Discovery {
	issuer := s.Issuer(forgeID)
	return Discovery{
		Issuer:                           issuer,
		JWKSURI:                          issuer + "/.well-known/jwks",
		ResponseTypesSupported:           []string{"id_token"},
		SubjectTypesSupported:            []string{"public"},
		IDTokenSigningAlgValuesSupported: []string{Algorithm},
		ScopesSupported:                  []string{"openid"},
		ClaimsSupported:                  SupportedClaims,
	}
}

func publicJWK(kid string, key *rsa.PublicKey) JWK {
	return JWK{
		KeyType:   "RSA",
		KeyID:     kid,
		Use:       "sig",
		Algorithm: Algorithm,
		Modulus:   b64(key.N.Bytes()),
		Exponent:  b64(big.NewInt(int64(key.E)).Bytes()),
	}
}

// thumbprint returns the RFC 7638 JWK thumbprint of a key, which serves as
// its key ID.
func thumbprint(key *rsa.PublicKey) string {
	jwk := publicJWK("", key)
	// RFC 7638: the required members in lexicographic order, no whitespace.
	canonical := `{"e":"` + jwk.Exponent + `","kty":"RSA","n":"` + jwk.Modulus + `"}`
	sum := sha256.Sum256([]byte(canonical))
	return b64(sum[:])
}

func b64(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}
