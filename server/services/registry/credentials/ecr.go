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
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"codefloe.com/crowci/crow/v7/server/model"
)

const ecrRoleSessionName = "crow-registry"

// ECR mints Amazon ECR authorization tokens, which are valid for 12 hours.
type ECR struct {
	// endpoint overrides the ECR and STS endpoints in tests.
	endpoint   string
	httpClient *http.Client
}

// NewECR returns the Amazon ECR provider.
func NewECR() *ECR {
	return &ECR{}
}

// Type returns model.RegistryTypeAWSECR.
func (p *ECR) Type() model.RegistryType { return model.RegistryTypeAWSECR }

// Mint calls ecr:GetAuthorizationToken, after assuming the configured role.
func (p *ECR) Mint(ctx context.Context, reg *model.Registry, auth AuthSource) (Credential, error) {
	cfg := reg.ProviderConfig
	region := cfg.Region
	if region == "" {
		region = model.ECRRegion(reg.Address)
	}

	var creds aws.CredentialsProvider
	switch authMode(reg) {
	case model.RegistryAuthStatic:
		creds = credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, auth.Secret(), "")
	default:
		// The OIDC mode is meant to use stscreds.NewWebIdentityRoleProvider
		// with auth.IDToken as its token retriever.
		return Credential{}, fmt.Errorf("%w: %s", ErrAuthModeNotSupported, authMode(reg))
	}

	awsCfg := aws.Config{Region: region, Credentials: creds}
	if p.httpClient != nil {
		awsCfg.HTTPClient = p.httpClient
	}
	if p.endpoint != "" {
		awsCfg.BaseEndpoint = aws.String(p.endpoint)
	}
	if cfg.RoleARN != "" {
		roleProvider := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(awsCfg), cfg.RoleARN, func(o *stscreds.AssumeRoleOptions) {
			o.RoleSessionName = ecrRoleSessionName
		})
		awsCfg.Credentials = aws.NewCredentialsCache(roleProvider)
	}

	out, err := ecr.NewFromConfig(awsCfg).GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{})
	if err != nil {
		return Credential{}, fmt.Errorf("amazon ECR: get authorization token: %w", err)
	}
	if len(out.AuthorizationData) == 0 || out.AuthorizationData[0].AuthorizationToken == nil {
		return Credential{}, errors.New("amazon ECR: no authorization data returned")
	}
	data := out.AuthorizationData[0]
	decoded, err := base64.StdEncoding.DecodeString(aws.ToString(data.AuthorizationToken))
	if err != nil {
		return Credential{}, fmt.Errorf("amazon ECR: decode authorization token: %w", err)
	}
	user, pass, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return Credential{}, errors.New("amazon ECR: malformed authorization token")
	}
	return Credential{Username: user, Password: pass, ExpiresAt: aws.ToTime(data.ExpiresAt)}, nil
}
