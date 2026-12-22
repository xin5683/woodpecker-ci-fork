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

// Package credentials mints short-lived container registry credentials from
// cloud providers (Amazon ECR, Google Artifact Registry, Azure Container
// Registry) and caches them until shortly before they expire.
package credentials

import (
	"context"
	"errors"
	"time"

	"codefloe.com/crowci/crow/v7/server/model"
)

var (
	// ErrProviderNotSupported is returned for a registry type without a provider.
	ErrProviderNotSupported = errors.New("registry type has no credential provider")
	// ErrIDTokenUnavailable is returned by an AuthSource that cannot issue OIDC tokens.
	ErrIDTokenUnavailable = errors.New("no OIDC identity token is available for this registry")
	// ErrAuthModeNotSupported is returned for an auth mode a provider does not implement.
	ErrAuthModeNotSupported = errors.New("registry auth mode is not supported")
)

// Credential is a username and password for a registry that expires.
type Credential struct {
	Username  string
	Password  string
	ExpiresAt time.Time
}

// AuthSource supplies what a provider authenticates to its cloud with. It is
// the seam between where a credential comes from and how a registry token is
// minted with it: today it hands out the cloud credential stored with the
// registry, and a pipeline OIDC token exchanged through workload identity
// federation is meant to come through IDToken.
type AuthSource interface {
	// Secret returns the stored cloud credential of the registry.
	Secret() string
	// IDToken returns an OIDC identity token for the audience.
	IDToken(ctx context.Context, audience string) (string, error)
}

// StaticAuth is an AuthSource with a stored secret and no identity tokens.
type StaticAuth struct {
	secret string
}

// NewStaticAuth returns an AuthSource for a stored secret.
func NewStaticAuth(secret string) StaticAuth {
	return StaticAuth{secret: secret}
}

// Secret returns the stored secret.
func (s StaticAuth) Secret() string { return s.secret }

// IDToken always fails: static credentials have no identity token.
func (s StaticAuth) IDToken(context.Context, string) (string, error) {
	return "", ErrIDTokenUnavailable
}

// Provider mints a registry credential for one registry type.
type Provider interface {
	// Type returns the registry type the provider mints credentials for.
	Type() model.RegistryType
	// Mint returns a fresh credential for the registry.
	Mint(ctx context.Context, reg *model.Registry, auth AuthSource) (Credential, error)
}

// authMode returns the auth mode of a registry, defaulting to static.
func authMode(reg *model.Registry) model.RegistryAuthMode {
	if reg.ProviderConfig.Auth == "" {
		return model.RegistryAuthStatic
	}
	return reg.ProviderConfig.Auth
}
