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

package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/danielgtaylor/huma/v2"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
)

var errRegistryCredentialsUnavailable = errors.New("this server cannot mint registry credentials")

// newRegistryFromBody builds a registry from a create request.
func newRegistryFromBody(body PostRegistryBody) *model.Registry {
	registry := &model.Registry{
		Address:  body.Address,
		Username: body.Username,
		Password: body.Password,
		Type:     body.Type,
	}
	if body.ProviderConfig != nil {
		registry.ProviderConfig = *body.ProviderConfig
	}
	return registry
}

// applyRegistryPatch applies an update request; empty fields keep their value.
// The type of a registry cannot change.
func applyRegistryPatch(registry *model.Registry, body PatchRegistryBody) {
	if body.Address != "" {
		registry.Address = body.Address
	}
	if body.Username != "" {
		registry.Username = body.Username
	}
	if body.Password != "" {
		registry.Password = body.Password
	}
	if body.ProviderConfig != nil {
		registry.ProviderConfig = *body.ProviderConfig
	}
}

// verifyRegistryCredentials mints a credential for a provider registry, so
// wrong cloud credentials are reported when the registry is saved rather than
// when a pipeline pulls from it. Static registries are not checked.
func verifyRegistryCredentials(ctx context.Context, registry *model.Registry) error {
	if !registry.EffectiveType().IsProvider() {
		return nil
	}
	minter := server.Config.Services.RegistryCredentials
	if minter == nil {
		return huma.Error422UnprocessableEntity(errRegistryCredentialsUnavailable.Error())
	}
	if err := minter.Verify(ctx, registry); err != nil {
		return huma.Error422UnprocessableEntity(fmt.Sprintf("Could not get credentials for registry %q: %s", registry.Address, err))
	}
	return nil
}
