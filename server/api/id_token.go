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
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/services/idtoken"
	"codefloe.com/crowci/crow/v7/server/store"
)

// idTokenCacheControl lets verifiers cache the discovery document and JWKS
// for a short while; a new key is published a day before it signs.
const idTokenCacheControl = "public, max-age=300"

// GetIDTokenDiscovery serves the OpenID Provider metadata of a forge's ID
// token issuer.
func GetIDTokenDiscovery(c *gin.Context) {
	forgeID, ok := idTokenForge(c)
	if !ok {
		return
	}
	setIDTokenCacheHeaders(c)
	c.JSON(http.StatusOK, server.Config.Services.IDToken.Discovery(forgeID))
}

// GetIDTokenJWKS serves the public keys that verify ID tokens. Every forge's
// issuer has the same keys.
func GetIDTokenJWKS(c *gin.Context) {
	if _, ok := idTokenForge(c); !ok {
		return
	}
	set, err := server.Config.Services.IDToken.JWKS()
	if err != nil {
		log.Error().Err(err).Msg("could not load the ID token keys")
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	setIDTokenCacheHeaders(c)
	c.JSON(http.StatusOK, set)
}

// setIDTokenCacheHeaders replaces the headers of the no-cache middleware.
func setIDTokenCacheHeaders(c *gin.Context) {
	c.Header("Cache-Control", idTokenCacheControl)
	c.Header("Expires", "")
}

// idTokenForge returns the forge of an issuer path, or answers 404 when ID
// tokens are off or the forge does not exist.
func idTokenForge(c *gin.Context) (int64, bool) {
	if server.Config.Services.IDToken == nil {
		c.AbortWithStatus(http.StatusNotFound)
		return 0, false
	}
	forgeID, err := strconv.ParseInt(c.Param("forge_id"), 10, 64)
	if err != nil || forgeID <= 0 {
		c.AbortWithStatus(http.StatusNotFound)
		return 0, false
	}
	if _, err := store.FromContext(c).ForgeGet(forgeID); err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return 0, false
	}
	return forgeID, true
}

type RotateIDTokenKeyInput struct {
	Revoke bool `query:"revoke" doc:"Also drop every other key from the JWKS, so verifiers that fetch it again reject tokens they signed"`
}

// RotateIDTokenKey creates a signing key that signs at once.
func RotateIDTokenKey(_ context.Context, input *RotateIDTokenKeyInput) (*struct{}, error) {
	issuer := server.Config.Services.IDToken
	if issuer == nil {
		return nil, huma.Error404NotFound("ID tokens are not enabled on this server")
	}
	if err := issuer.Rotate(input.Revoke); err != nil {
		if errors.Is(err, idtoken.ErrRotationInProgress) {
			return nil, huma.Error409Conflict(err.Error())
		}
		log.Error().Err(err).Msg("could not rotate the ID token key")
		return nil, huma.Error500InternalServerError("could not rotate the ID token key")
	}
	log.Info().Bool("revoke", input.Revoke).Msg("rotated the ID token signing key")
	return nil, nil
}
