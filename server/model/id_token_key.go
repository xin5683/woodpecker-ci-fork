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

package model

// IDTokenKey is a key that signs the OIDC ID tokens of pipeline steps. It is
// published in the JWKS from the moment it is created and signs from
// ActiveFrom on, until a newer key becomes active.
type IDTokenKey struct {
	ID         int64  `bun:"id,pk,autoincrement"`
	KID        string `bun:"kid"`
	Algorithm  string `bun:"algorithm"`
	PrivateKey string `bun:"private_key"`
	Created    int64  `bun:"created"`
	ActiveFrom int64  `bun:"active_from"`
}

// TableName returns the database table name.
func (IDTokenKey) TableName() string {
	return "id_token_keys"
}
