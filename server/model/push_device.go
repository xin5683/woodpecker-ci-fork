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

const (
	// PushPlatformIOS is an Apple device, reached through the Apple Push Notification service.
	PushPlatformIOS = "ios"
	// PushPlatformAndroid is an Android device, reached through Firebase Cloud Messaging.
	PushPlatformAndroid = "android"
)

// PushDevice is a mobile device that receives push notifications for a user
// through the push relay. The token is unique across the server.
type PushDevice struct {
	bun.BaseModel `bun:"table:push_devices"`

	ID       int64  `json:"id"       bun:"id,pk,autoincrement"`
	UserID   int64  `json:"-"        bun:"user_id,notnull"`
	Token    string `json:"token"    bun:"token,notnull,unique"`
	Platform string `json:"platform" bun:"platform,notnull"`
	Name     string `json:"name"     bun:"name,notnull"`
	Created  int64  `json:"created"  bun:"created,notnull,default:0"`
	Updated  int64  `json:"updated"  bun:"updated,notnull,default:0"`
} //	@name	PushDevice
