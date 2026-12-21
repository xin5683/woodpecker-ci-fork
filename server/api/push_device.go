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
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/router/middleware/session"
	"codefloe.com/crowci/crow/v7/server/store"
)

// PushDeviceBody registers a device for push notifications.
type PushDeviceBody struct {
	Token    string `json:"token"          doc:"the APNs device token, hex"           minLength:"64" maxLength:"200" pattern:"^[0-9a-fA-F]+$"`
	Platform string `json:"platform"       doc:"the push platform"                    enum:"ios"`
	Name     string `json:"name,omitempty" doc:"a name for the device, shown to the user" maxLength:"255"`
}

// PutUserPushDeviceInput is the request of PUT /user/push-devices.
type PutUserPushDeviceInput struct {
	Body PushDeviceBody
}

// DeleteUserPushDeviceInput is the request of DELETE /user/push-devices/{token}.
type DeleteUserPushDeviceInput struct {
	Token string `path:"token" doc:"the APNs device token, hex" maxLength:"200"`
}

func errPushDisabled() error {
	return huma.Error404NotFound("push notifications are not enabled on this server")
}

// PutUserPushDevice registers the device for the current user, or refreshes it.
// A token registered for another user moves to the current one.
func PutUserPushDevice(ctx context.Context, input *PutUserPushDeviceInput) (*struct{}, error) {
	if server.Config.Services.Push == nil {
		return nil, errPushDisabled()
	}
	c := ginCtx(ctx)
	device := &model.PushDevice{
		UserID:   session.User(c).ID,
		Token:    strings.ToLower(input.Body.Token),
		Platform: input.Body.Platform,
		Name:     strings.TrimSpace(input.Body.Name),
	}
	if err := store.FromContext(c).PushDeviceRegister(device); err != nil {
		return nil, huma.Error500InternalServerError("failed to register push device", err)
	}
	return nil, nil
}

// DeleteUserPushDevice removes the device of the current user. A device that
// is not registered for the user is not an error.
func DeleteUserPushDevice(ctx context.Context, input *DeleteUserPushDeviceInput) (*struct{}, error) {
	if server.Config.Services.Push == nil {
		return nil, errPushDisabled()
	}
	c := ginCtx(ctx)
	if err := store.FromContext(c).PushDeviceDelete(session.User(c).ID, strings.ToLower(input.Token)); err != nil {
		return nil, huma.Error500InternalServerError("failed to delete push device", err)
	}
	return nil, nil
}
