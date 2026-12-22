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
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

const ecrTestAddress = "123456789012.dkr.ecr.eu-central-1.amazonaws.com"

func TestECRMint(t *testing.T) {
	expires := time.Now().Add(12 * time.Hour).Truncate(time.Second)

	var assumed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if target := r.Header.Get("X-Amz-Target"); target != "" {
			assert.Equal(t, "AmazonEC2ContainerRegistry_V20150921.GetAuthorizationToken", target)
			assert.Contains(t, r.Header.Get("Authorization"), "/eu-central-1/ecr/", "the region comes from the address")
			if assumed.Load() {
				assert.Contains(t, r.Header.Get("Authorization"), "Credential=ASIAROLE/", "the token is minted as the assumed role")
			} else {
				assert.Contains(t, r.Header.Get("Authorization"), "Credential=AKIATEST/")
			}
			token := base64.StdEncoding.EncodeToString([]byte("AWS:ecr-password"))
			fmt.Fprintf(w, `{"authorizationData":[{"authorizationToken":%q,"expiresAt":%d}]}`, token, expires.Unix())
			return
		}
		form, err := url.ParseQuery(string(body))
		require.NoError(t, err)
		assert.Equal(t, "AssumeRole", form.Get("Action"))
		assert.Equal(t, "arn:aws:iam::123456789012:role/crow-pull", form.Get("RoleArn"))
		assert.Equal(t, ecrRoleSessionName, form.Get("RoleSessionName"))
		assumed.Store(true)
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<AssumeRoleResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleResult>
<Credentials><AccessKeyId>ASIAROLE</AccessKeyId><SecretAccessKey>role-secret</SecretAccessKey><SessionToken>session</SessionToken><Expiration>2099-01-01T00:00:00Z</Expiration></Credentials>
<AssumedRoleUser><Arn>arn:aws:sts::123456789012:assumed-role/crow-pull/crow-registry</Arn><AssumedRoleId>AROA:crow-registry</AssumedRoleId></AssumedRoleUser>
</AssumeRoleResult></AssumeRoleResponse>`)
	}))
	defer srv.Close()

	provider := &ECR{endpoint: srv.URL, httpClient: srv.Client()}
	reg := &model.Registry{
		Type:           model.RegistryTypeAWSECR,
		Address:        ecrTestAddress,
		ProviderConfig: model.RegistryProviderConfig{AccessKeyID: "AKIATEST"},
	}

	cred, err := provider.Mint(context.Background(), reg, NewStaticAuth("secret"))
	require.NoError(t, err)
	assert.Equal(t, "AWS", cred.Username)
	assert.Equal(t, "ecr-password", cred.Password)
	assert.True(t, expires.Equal(cred.ExpiresAt), "expires at %s, not %s", cred.ExpiresAt, expires)
	assert.False(t, assumed.Load())

	t.Run("assumes the role first", func(t *testing.T) {
		reg := *reg
		reg.ProviderConfig.RoleARN = "arn:aws:iam::123456789012:role/crow-pull"
		cred, err := provider.Mint(context.Background(), &reg, NewStaticAuth("secret"))
		require.NoError(t, err)
		assert.True(t, assumed.Load())
		assert.Equal(t, "ecr-password", cred.Password)
	})
}

func TestECRMintError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"__type":"UnrecognizedClientException","message":"The security token included in the request is invalid."}`)
	}))
	defer srv.Close()

	provider := &ECR{endpoint: srv.URL, httpClient: srv.Client()}
	reg := &model.Registry{Type: model.RegistryTypeAWSECR, Address: ecrTestAddress, ProviderConfig: model.RegistryProviderConfig{AccessKeyID: "AKIATEST"}}
	_, err := provider.Mint(context.Background(), reg, NewStaticAuth("wrong"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "security token included in the request is invalid")
}

func serviceAccountKey(t *testing.T, tokenURI string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	out, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"client_email":   "crow@example.iam.gserviceaccount.com",
		"private_key_id": "key-1",
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"token_uri":      tokenURI,
	})
	require.NoError(t, err)
	return string(out)
}

func TestGARMint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", r.Form.Get("grant_type"))
		assert.NotEmpty(t, r.Form.Get("assertion"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"ya29.token","token_type":"Bearer","expires_in":3600}`)
	}))
	defer srv.Close()

	var foreignCalled atomic.Bool
	foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreignCalled.Store(true) }))
	defer foreign.Close()

	provider := &GAR{tokenURL: srv.URL, httpClient: srv.Client()}
	reg := &model.Registry{Type: model.RegistryTypeGCPArtifactRegistry, Address: "europe-docker.pkg.dev"}
	cred, err := provider.Mint(context.Background(), reg, NewStaticAuth(serviceAccountKey(t, foreign.URL)))
	require.NoError(t, err)
	assert.Equal(t, "oauth2accesstoken", cred.Username)
	assert.Equal(t, "ya29.token", cred.Password)
	assert.WithinDuration(t, time.Now().Add(time.Hour), cred.ExpiresAt, time.Minute)
	assert.False(t, foreignCalled.Load(), "the token_uri of a key is ignored")
}

func TestGARMintRejectsBadKey(t *testing.T) {
	_, err := NewGAR().Mint(context.Background(), &model.Registry{Type: model.RegistryTypeGCPArtifactRegistry}, NewStaticAuth("{}"))
	require.Error(t, err)
}

type fakeTokenCredential struct{ token string }

func (f fakeTokenCredential) GetToken(_ context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	if len(opts.Scopes) != 1 || opts.Scopes[0] != acrAADScope {
		return azcore.AccessToken{}, fmt.Errorf("unexpected scopes %v", opts.Scopes)
	}
	return azcore.AccessToken{Token: f.token, ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func testJWT(exp time.Time) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"RS256"}`)) + "." +
		enc.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp.Unix())) + ".signature"
}

func TestACRMint(t *testing.T) {
	exp := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	refresh := testJWT(exp)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "access_token", r.Form.Get("grant_type"))
		assert.Equal(t, "crowci.azurecr.io", r.Form.Get("service"))
		assert.Equal(t, "tenant", r.Form.Get("tenant"))
		assert.Equal(t, "aad-token", r.Form.Get("access_token"))
		fmt.Fprintf(w, `{"refresh_token":%q}`, refresh)
	}))
	defer srv.Close()

	var gotTenant, gotClient, gotSecret string
	provider := &ACR{
		newCredential: func(tenantID, clientID, secret string) (azcore.TokenCredential, error) {
			gotTenant, gotClient, gotSecret = tenantID, clientID, secret
			return fakeTokenCredential{token: "aad-token"}, nil
		},
		exchangeURL: func(address string) string {
			assert.Equal(t, "crowci.azurecr.io", address)
			return srv.URL
		},
		httpClient: srv.Client(),
	}
	reg := &model.Registry{
		Type:           model.RegistryTypeAzureACR,
		Address:        "crowci.azurecr.io",
		ProviderConfig: model.RegistryProviderConfig{TenantID: "tenant", ClientID: "client"},
	}
	cred, err := provider.Mint(context.Background(), reg, NewStaticAuth("client-secret"))
	require.NoError(t, err)
	assert.Equal(t, []string{"tenant", "client", "client-secret"}, []string{gotTenant, gotClient, gotSecret})
	assert.Equal(t, acrUsername, cred.Username)
	assert.Equal(t, refresh, cred.Password)
	assert.True(t, exp.Equal(cred.ExpiresAt))
}

func TestACRMintExchangeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"errors":[{"code":"UNAUTHORIZED"}]}`)
	}))
	defer srv.Close()

	provider := &ACR{
		newCredential: func(string, string, string) (azcore.TokenCredential, error) {
			return fakeTokenCredential{token: "aad-token"}, nil
		},
		exchangeURL: func(string) string { return srv.URL },
		httpClient:  srv.Client(),
	}
	_, err := provider.Mint(context.Background(), &model.Registry{Type: model.RegistryTypeAzureACR, Address: "crowci.azurecr.io"}, NewStaticAuth("s"))
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "401"), err.Error())
}

func TestACRDoesNotFollowRedirects(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected.Store(true) }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	provider := NewACR()
	provider.newCredential = func(string, string, string) (azcore.TokenCredential, error) {
		return fakeTokenCredential{token: "aad-token"}, nil
	}
	provider.exchangeURL = func(string) string { return srv.URL }
	_, err := provider.Mint(context.Background(), &model.Registry{Type: model.RegistryTypeAzureACR, Address: "crowci.azurecr.io"}, NewStaticAuth("s"))
	require.Error(t, err)
	assert.False(t, redirected.Load(), "the Microsoft Entra token is not sent on")
}

func TestJWTExpiry(t *testing.T) {
	exp := time.Unix(2000000000, 0)
	got, ok := jwtExpiry(testJWT(exp))
	assert.True(t, ok)
	assert.True(t, exp.Equal(got))

	_, ok = jwtExpiry("opaque-token")
	assert.False(t, ok)
}

func TestProvidersRejectUnknownAuthMode(t *testing.T) {
	for _, provider := range []Provider{NewECR(), NewGAR(), NewACR()} {
		reg := &model.Registry{Type: provider.Type(), ProviderConfig: model.RegistryProviderConfig{Auth: "oidc"}}
		_, err := provider.Mint(context.Background(), reg, NewStaticAuth("s"))
		assert.ErrorIs(t, err, ErrAuthModeNotSupported, provider.Type())
	}
}
