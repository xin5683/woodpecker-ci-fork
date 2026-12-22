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
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"codefloe.com/crowci/crow/v7/server/model"
)

const (
	// ACR expects this fixed user name with a refresh token.
	acrUsername = "00000000-0000-0000-0000-000000000000"
	// ACR accepts a Microsoft Entra token of this scope for the exchange.
	acrAADScope = "https://management.azure.com/.default"
	// A refresh token without a readable expiry is assumed to last this long.
	acrFallbackLifetime = time.Hour
	// At most this much of the exchange response is read.
	acrMaxResponse = 1 << 20
	// At most this much of a failed exchange's response goes into the error.
	acrMaxErrorBody = 512
	// A JWT has a header, a payload and a signature.
	jwtParts = 3
)

// ACR mints Azure Container Registry refresh tokens, which are valid for
// about three hours, by exchanging a Microsoft Entra access token.
type ACR struct {
	// newCredential and exchangeURL are replaced in tests.
	newCredential func(tenantID, clientID, secret string) (azcore.TokenCredential, error)
	exchangeURL   func(address string) string
	httpClient    *http.Client
}

// NewACR returns the Azure Container Registry provider.
func NewACR() *ACR {
	return &ACR{
		newCredential: func(tenantID, clientID, secret string) (azcore.TokenCredential, error) {
			return azidentity.NewClientSecretCredential(tenantID, clientID, secret, nil)
		},
		exchangeURL: func(address string) string {
			return "https://" + address + "/oauth2/exchange"
		},
		// The request body holds a Microsoft Entra token, which a redirect
		// would send to another URL.
		httpClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

// Type returns model.RegistryTypeAzureACR.
func (p *ACR) Type() model.RegistryType { return model.RegistryTypeAzureACR }

// Mint gets a Microsoft Entra token for the service principal and exchanges it
// at the registry for a refresh token.
func (p *ACR) Mint(ctx context.Context, reg *model.Registry, auth AuthSource) (Credential, error) {
	cfg := reg.ProviderConfig

	var cred azcore.TokenCredential
	switch authMode(reg) {
	case model.RegistryAuthStatic:
		c, err := p.newCredential(cfg.TenantID, cfg.ClientID, auth.Secret())
		if err != nil {
			return Credential{}, fmt.Errorf("azure container registry: %w", err)
		}
		cred = c
	default:
		// The OIDC mode is meant to use azidentity.NewClientAssertionCredential
		// with auth.IDToken as its assertion callback.
		return Credential{}, fmt.Errorf("%w: %s", ErrAuthModeNotSupported, authMode(reg))
	}

	aadToken, err := cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{acrAADScope}})
	if err != nil {
		return Credential{}, fmt.Errorf("azure container registry: get Microsoft Entra token: %w", err)
	}

	form := url.Values{
		"grant_type":   {"access_token"},
		"service":      {reg.Address},
		"tenant":       {cfg.TenantID},
		"access_token": {aadToken.Token},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.exchangeURL(reg.Address), strings.NewReader(form.Encode()))
	if err != nil {
		return Credential{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return Credential{}, fmt.Errorf("azure container registry: token exchange: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, acrMaxResponse))
	if err != nil {
		return Credential{}, fmt.Errorf("azure container registry: token exchange: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		if len(body) > acrMaxErrorBody {
			body = body[:acrMaxErrorBody]
		}
		return Credential{}, fmt.Errorf("azure container registry: token exchange returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var out struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Credential{}, fmt.Errorf("azure container registry: token exchange: %w", err)
	}
	if out.RefreshToken == "" {
		return Credential{}, errors.New("azure container registry: token exchange returned no refresh token")
	}

	expiresAt, ok := jwtExpiry(out.RefreshToken)
	if !ok {
		expiresAt = time.Now().Add(acrFallbackLifetime)
	}
	return Credential{Username: acrUsername, Password: out.RefreshToken, ExpiresAt: expiresAt}, nil
}

// jwtExpiry reads the exp claim of a JWT without verifying it. The token comes
// straight from the registry and is only passed back to it.
func jwtExpiry(token string) (time.Time, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != jwtParts {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}
