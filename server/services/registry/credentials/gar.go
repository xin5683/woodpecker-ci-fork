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
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"codefloe.com/crowci/crow/v7/server/model"
)

const (
	garScope    = "https://www.googleapis.com/auth/cloud-platform"
	garUsername = "oauth2accesstoken"
)

// GAR mints Google OAuth access tokens for Artifact Registry, which are valid
// for one hour.
type GAR struct {
	// tokenURL overrides Google's token endpoint in tests. The token_uri of
	// a key is ignored, so a key cannot point the server at another host.
	tokenURL   string
	httpClient *http.Client
}

// NewGAR returns the Google Artifact Registry provider.
func NewGAR() *GAR {
	return &GAR{}
}

// Type returns model.RegistryTypeGCPArtifactRegistry.
func (p *GAR) Type() model.RegistryType { return model.RegistryTypeGCPArtifactRegistry }

// Mint exchanges the service account key for an access token.
func (p *GAR) Mint(ctx context.Context, reg *model.Registry, auth AuthSource) (Credential, error) {
	if p.httpClient != nil {
		ctx = context.WithValue(ctx, oauth2.HTTPClient, p.httpClient)
	}

	var source oauth2.TokenSource
	switch authMode(reg) {
	case model.RegistryAuthStatic:
		conf, err := google.JWTConfigFromJSON([]byte(auth.Secret()), garScope)
		if err != nil {
			return Credential{}, fmt.Errorf("google artifact registry: read service account key: %w", err)
		}
		conf.TokenURL = google.JWTTokenURL
		if p.tokenURL != "" {
			conf.TokenURL = p.tokenURL
		}
		source = conf.TokenSource(ctx)
	default:
		// The OIDC mode is meant to use golang.org/x/oauth2/google/externalaccount
		// with a SubjectTokenSupplier that calls auth.IDToken.
		return Credential{}, fmt.Errorf("%w: %s", ErrAuthModeNotSupported, authMode(reg))
	}

	token, err := source.Token()
	if err != nil {
		return Credential{}, fmt.Errorf("google artifact registry: get access token: %w", err)
	}
	return Credential{Username: garUsername, Password: token.AccessToken, ExpiresAt: token.Expiry}, nil
}
