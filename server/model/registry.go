// Copyright 2021 Woodpecker Authors
// Copyright 2018 Drone.IO Inc.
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

package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/uptrace/bun"
)

var (
	errRegistryAddressInvalid  = errors.New("invalid registry address")
	errRegistryAddressNotHost  = errors.New("invalid registry address: use the registry hostname only (e.g. docker.io or registry.example.com:5000), without scheme or path")
	errRegistryUsernameInvalid = errors.New("invalid registry username")
	errRegistryPasswordInvalid = errors.New("invalid registry password")
	errRegistryTypeInvalid     = errors.New("invalid registry type")
	errRegistryAuthInvalid     = errors.New("invalid registry auth mode: only static is supported")
	errRegistryProviderConfig  = errors.New("invalid registry provider configuration")
)

// RegistryType names how Crow gets the credentials of a registry.
type RegistryType string //	@name	RegistryType

const (
	// RegistryTypeStatic uses the stored username and password as they are.
	RegistryTypeStatic RegistryType = "static"
	// RegistryTypeAWSECR mints an Amazon ECR authorization token.
	RegistryTypeAWSECR RegistryType = "aws_ecr"
	// RegistryTypeGCPArtifactRegistry mints a Google OAuth access token.
	RegistryTypeGCPArtifactRegistry RegistryType = "gcp_artifact_registry"
	// RegistryTypeAzureACR mints an Azure Container Registry refresh token.
	RegistryTypeAzureACR RegistryType = "azure_acr"
)

// ValidRegistryTypes lists all supported registry types.
var ValidRegistryTypes = []RegistryType{
	RegistryTypeStatic,
	RegistryTypeAWSECR,
	RegistryTypeGCPArtifactRegistry,
	RegistryTypeAzureACR,
}

// IsProvider reports whether credentials of this type are minted by a cloud
// provider rather than stored.
func (t RegistryType) IsProvider() bool {
	return t != "" && t != RegistryTypeStatic
}

// RegistryAuthMode names what a provider registry authenticates to its cloud
// with. Only stored static cloud credentials exist today; exchanging a pipeline
// OIDC token (workload identity federation) is meant to be added as a mode.
type RegistryAuthMode string

// RegistryAuthStatic authenticates with the cloud credential stored encrypted in
// the registry's password.
const RegistryAuthStatic RegistryAuthMode = "static"

// RegistryProviderConfig holds the non-secret settings of a provider registry.
// The secret part (AWS secret access key, Google service account key, Azure
// client secret) is stored in Registry.Password, which is encrypted at rest and
// never returned by the API.
type RegistryProviderConfig struct {
	// Auth is the auth mode; empty means static.
	Auth RegistryAuthMode `json:"auth,omitempty"`
	// Region is the AWS region; empty means the region in the ECR address.
	Region string `json:"region,omitempty"`
	// AccessKeyID is the AWS access key ID.
	AccessKeyID string `json:"access_key_id,omitempty"`
	// RoleARN is an optional AWS IAM role assumed before the token is minted.
	RoleARN string `json:"role_arn,omitempty"`
	// TenantID is the Microsoft Entra tenant ID.
	TenantID string `json:"tenant_id,omitempty"`
	// ClientID is the Microsoft Entra application (client) ID.
	ClientID string `json:"client_id,omitempty"`
} //	@name	RegistryProviderConfig

func (c RegistryProviderConfig) Value() (driver.Value, error) { return jsonValue(c) }
func (c *RegistryProviderConfig) Scan(src any) error          { return jsonScan(src, c) }

var (
	ecrAddressPattern     = regexp.MustCompile(`^\d{12}\.dkr\.ecr(?:-fips)?\.([a-z0-9-]+)\.amazonaws\.com(?:\.cn)?$`)
	garAddressPattern     = regexp.MustCompile(`^(?:[a-z0-9-]+-docker\.pkg\.dev|(?:[a-z]+\.)?gcr\.io)$`)
	acrAddressPattern     = regexp.MustCompile(`^[a-z0-9]{5,50}\.azurecr\.io$`)
	awsRegionPattern      = regexp.MustCompile(`^[a-z]{2}(?:-[a-z]+)+-\d$`)
	awsRoleARNPattern     = regexp.MustCompile(`^arn:aws[a-z-]*:iam::\d{12}:role/.+$`)
	azureIdentifierFormat = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// ECRRegion returns the AWS region of an Amazon ECR registry address, or an
// empty string when the address is not an ECR address.
func ECRRegion(address string) string {
	m := ecrAddressPattern.FindStringSubmatch(address)
	if m == nil {
		return ""
	}
	return m[1]
}

// Registry represents a docker registry with credentials.
type Registry struct {
	bun.BaseModel `bun:"table:registries"`

	ID        int64  `json:"id"         bun:"id,pk,autoincrement"`
	OrgID     int64  `json:"org_id"     bun:"org_id,notnull,default:0,unique:registry_org_repo_address"`
	RepoID    int64  `json:"repo_id"    bun:"repo_id,notnull,default:0,unique:registry_org_repo_address"`
	Address   string `json:"address"    bun:"address,notnull,unique:registry_org_repo_address"`
	Username  string `json:"username"   bun:"username,type:varchar(2000)"`
	Password  string `json:"password"   bun:"password,type:text"`
	ReadOnly  bool   `json:"readonly"   bun:"-"`
	CreatedAt int64  `json:"created_at" bun:",nullzero"`
	UpdatedAt int64  `json:"updated_at" bun:",nullzero"`

	// Type names how credentials are obtained; empty means static.
	Type RegistryType `json:"type" bun:"type,notnull,default:'static'"`
	// ProviderConfig holds the non-secret settings of a provider type.
	ProviderConfig RegistryProviderConfig `json:"provider_config,omitzero" bun:"provider_config,type:text"`
} //	@name	Registry

func (r Registry) TableName() string {
	return "registries"
}

// Global registry.
func (r Registry) IsGlobal() bool {
	return r.RepoID == 0 && r.OrgID == 0
}

// Organization registry.
func (r Registry) IsOrganization() bool {
	return r.RepoID == 0 && r.OrgID != 0
}

// Repository registry.
func (r Registry) IsRepository() bool {
	return r.RepoID != 0 && r.OrgID == 0
}

// EffectiveType returns the registry type, treating an empty type as static.
func (r *Registry) EffectiveType() RegistryType {
	if r.Type == "" {
		return RegistryTypeStatic
	}
	return r.Type
}

// Normalize sets the stored form of a registry: an empty type becomes static,
// a provider registry keeps no username, and a static one no provider config.
func (r *Registry) Normalize() {
	r.Type = r.EffectiveType()
	if r.Type.IsProvider() {
		r.Username = ""
		if r.ProviderConfig.Auth == "" {
			r.ProviderConfig.Auth = RegistryAuthStatic
		}
		return
	}
	r.ProviderConfig = RegistryProviderConfig{}
}

// Validate validates the registry information.
func (r *Registry) Validate() error {
	switch {
	case len(r.Address) == 0:
		return errRegistryAddressInvalid
	// Images are matched to registries by hostname only, so a path never matches.
	case strings.ContainsAny(r.Address, "/?#@ \t"):
		return errRegistryAddressNotHost
	case len(r.Password) == 0:
		return errRegistryPasswordInvalid
	}

	if _, err := url.Parse(r.Address); err != nil {
		return err
	}

	switch r.EffectiveType() {
	case RegistryTypeStatic:
		if len(r.Username) == 0 {
			return errRegistryUsernameInvalid
		}
		return nil
	case RegistryTypeAWSECR, RegistryTypeGCPArtifactRegistry, RegistryTypeAzureACR:
		return r.validateProvider()
	default:
		return errRegistryTypeInvalid
	}
}

func (r *Registry) validateProvider() error {
	c := r.ProviderConfig
	if c.Auth != "" && c.Auth != RegistryAuthStatic {
		return errRegistryAuthInvalid
	}
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", errRegistryProviderConfig, fmt.Sprintf(format, args...))
	}

	switch r.Type {
	case RegistryTypeAWSECR:
		if !ecrAddressPattern.MatchString(r.Address) {
			return fmt.Errorf("%w: an Amazon ECR address looks like 123456789012.dkr.ecr.eu-central-1.amazonaws.com", errRegistryAddressInvalid)
		}
		if c.Region != "" && !awsRegionPattern.MatchString(c.Region) {
			return invalid("region %q is not an AWS region", c.Region)
		}
		if c.AccessKeyID == "" {
			return invalid("the AWS access key ID is required")
		}
		if c.RoleARN != "" && !awsRoleARNPattern.MatchString(c.RoleARN) {
			return invalid("role ARN %q is not an IAM role ARN", c.RoleARN)
		}
	case RegistryTypeGCPArtifactRegistry:
		if !garAddressPattern.MatchString(r.Address) {
			return fmt.Errorf("%w: a Google Artifact Registry address looks like europe-docker.pkg.dev", errRegistryAddressInvalid)
		}
		var key struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(r.Password), &key); err != nil || key.Type != "service_account" {
			return fmt.Errorf("%w: the secret must be a Google service account key in JSON", errRegistryPasswordInvalid)
		}
	case RegistryTypeAzureACR:
		if !acrAddressPattern.MatchString(r.Address) {
			return fmt.Errorf("%w: an Azure Container Registry address looks like myregistry.azurecr.io", errRegistryAddressInvalid)
		}
		if !azureIdentifierFormat.MatchString(c.TenantID) {
			return invalid("the tenant ID must be a GUID")
		}
		if !azureIdentifierFormat.MatchString(c.ClientID) {
			return invalid("the client ID must be a GUID")
		}
	}
	return nil
}

// Copy makes a copy of the registry without the password.
func (r *Registry) Copy() *Registry {
	return &Registry{
		ID:             r.ID,
		OrgID:          r.OrgID,
		RepoID:         r.RepoID,
		Address:        r.Address,
		Username:       r.Username,
		Type:           r.EffectiveType(),
		ProviderConfig: r.ProviderConfig,
		ReadOnly:       r.ReadOnly,
	}
}

// RegistryWithOrg extends Registry with organization context for user views.
type RegistryWithOrg struct {
	Registry
	OrgName   string `json:"org_name"`
	ScopeType string `json:"scope_type"`           // "user", "org", or "global"
	ForgeID   int64  `json:"forge_id,omitempty"`   // forge ID for multi-forge display
	ForgeName string `json:"forge_name,omitempty"` // forge hostname for multi-forge display
	ForgeIcon string `json:"forge_icon,omitempty"` // forge icon name/URL for multi-forge display
	ForgeType string `json:"forge_type,omitempty"` // forge type (github, gitlab, etc.) for icon fallback
} //	@name	RegistryWithOrg

// WithOrg creates a RegistryWithOrg from a Registry with the given org name.
func (r *Registry) WithOrg(orgName string, isPersonalOrg bool, forgeID int64, forgeName, forgeIcon, forgeType string) *RegistryWithOrg {
	scopeType := "org"
	if r.IsGlobal() {
		scopeType = "global"
	} else if isPersonalOrg {
		scopeType = "user"
	}
	return &RegistryWithOrg{
		Registry:  *r,
		OrgName:   orgName,
		ScopeType: scopeType,
		ForgeID:   forgeID,
		ForgeName: forgeName,
		ForgeIcon: forgeIcon,
		ForgeType: forgeType,
	}
}
