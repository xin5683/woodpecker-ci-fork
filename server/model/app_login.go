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

import "github.com/uptrace/bun"

// AppLoginCode is a pending one-time code the mobile app exchanges for an
// access token. Only the SHA-256 of the code is stored.
type AppLoginCode struct {
	bun.BaseModel `bun:"table:app_login_codes"`

	CodeHash      string `bun:"code_hash,pk,type:varchar(64)"`
	UserID        int64  `bun:"user_id,notnull"`
	CodeChallenge string `bun:"code_challenge,type:varchar(64),notnull"`
	Device        string `bun:"device,type:varchar(255),notnull"`
	Expires       int64  `bun:"expires,notnull"`
	Created       int64  `bun:"created,notnull"`
}
