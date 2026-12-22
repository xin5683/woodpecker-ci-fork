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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server"
	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/push"
	"codefloe.com/crowci/crow/v7/server/store"
)

// pushDeviceFakeStore keeps devices by token, like the unique index.
type pushDeviceFakeStore struct {
	store.Store
	devices map[string]*model.PushDevice
}

func (f *pushDeviceFakeStore) PushDeviceRegister(d *model.PushDevice) error {
	cp := *d
	f.devices[d.Token] = &cp
	return nil
}

func (f *pushDeviceFakeStore) PushDeviceDelete(userID int64, token string) error {
	if d, ok := f.devices[token]; ok && d.UserID == userID {
		delete(f.devices, token)
	}
	return nil
}

var testDeviceToken = strings.Repeat("ab", 32)

func pushDeviceCtx(f *pushDeviceFakeStore, user *model.User) context.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPut, "/", nil)
	c.Set("store", f)
	c.Set("user", user)
	return testCtx(c)
}

// withPush turns push on for the test.
func withPush(t *testing.T) {
	t.Helper()
	orig := server.Config.Services.Push
	svc := push.New(t.Context(), nil, push.Config{RelayURL: "http://relay.invalid"})
	server.Config.Services.Push = svc
	t.Cleanup(func() {
		svc.Close()
		server.Config.Services.Push = orig
	})
}

func TestPushDevicesNotFoundWhenPushIsOff(t *testing.T) {
	orig := server.Config.Services.Push
	server.Config.Services.Push = nil
	defer func() { server.Config.Services.Push = orig }()

	f := &pushDeviceFakeStore{devices: map[string]*model.PushDevice{}}
	ctx := pushDeviceCtx(f, &model.User{ID: 1})
	_, err := PutUserPushDevice(ctx, &PutUserPushDeviceInput{Body: PushDeviceBody{Token: testDeviceToken, Platform: model.PushPlatformIOS}})
	assert.Equal(t, http.StatusNotFound, watchStatus(t, err))
	_, err = DeleteUserPushDevice(ctx, &DeleteUserPushDeviceInput{Token: testDeviceToken})
	assert.Equal(t, http.StatusNotFound, watchStatus(t, err))
	assert.Empty(t, f.devices)
}

func TestPutUserPushDevice(t *testing.T) {
	withPush(t)
	f := &pushDeviceFakeStore{devices: map[string]*model.PushDevice{}}

	out, err := PutUserPushDevice(pushDeviceCtx(f, &model.User{ID: 1}), &PutUserPushDeviceInput{Body: PushDeviceBody{
		Token: strings.ToUpper(testDeviceToken), Platform: model.PushPlatformIOS, Name: " iPhone ",
	}})
	require.NoError(t, err)
	assert.Nil(t, out)
	require.Contains(t, f.devices, testDeviceToken, "the token is stored in lower case")
	assert.Equal(t, int64(1), f.devices[testDeviceToken].UserID)
	assert.Equal(t, "iPhone", f.devices[testDeviceToken].Name)

	// Another user registering the token takes it over.
	_, err = PutUserPushDevice(pushDeviceCtx(f, &model.User{ID: 2}), &PutUserPushDeviceInput{Body: PushDeviceBody{Token: testDeviceToken, Platform: model.PushPlatformIOS}})
	require.NoError(t, err)
	assert.Len(t, f.devices, 1)
	assert.Equal(t, int64(2), f.devices[testDeviceToken].UserID)
}

func TestDeleteUserPushDevice(t *testing.T) {
	withPush(t)
	f := &pushDeviceFakeStore{devices: map[string]*model.PushDevice{
		testDeviceToken: {UserID: 1, Token: testDeviceToken, Platform: model.PushPlatformIOS},
	}}

	// Another user's device stays, and the call still succeeds.
	_, err := DeleteUserPushDevice(pushDeviceCtx(f, &model.User{ID: 2}), &DeleteUserPushDeviceInput{Token: testDeviceToken})
	require.NoError(t, err)
	assert.Len(t, f.devices, 1)

	_, err = DeleteUserPushDevice(pushDeviceCtx(f, &model.User{ID: 1}), &DeleteUserPushDeviceInput{Token: strings.ToUpper(testDeviceToken)})
	require.NoError(t, err)
	assert.Empty(t, f.devices)

	// Deleting again is not an error.
	_, err = DeleteUserPushDevice(pushDeviceCtx(f, &model.User{ID: 1}), &DeleteUserPushDeviceInput{Token: testDeviceToken})
	require.NoError(t, err)
}

func TestAndroidPushDevice(t *testing.T) {
	withPush(t)
	f := &pushDeviceFakeStore{devices: map[string]*model.PushDevice{}}
	ctx := pushDeviceCtx(f, &model.User{ID: 1})
	token := "fGx_9QaHun4MxP5ego-Kwt"

	_, err := PutUserPushDevice(ctx, &PutUserPushDeviceInput{Body: PushDeviceBody{Token: token, Platform: model.PushPlatformAndroid}})
	require.NoError(t, err)
	require.Contains(t, f.devices, token, "an installation ID keeps its case")
	assert.Equal(t, model.PushPlatformAndroid, f.devices[token].Platform)

	_, err = DeleteUserPushDevice(ctx, &DeleteUserPushDeviceInput{Token: token})
	require.NoError(t, err)
	assert.Empty(t, f.devices)
}

func TestPutUserPushDeviceRefusesMalformedIOSToken(t *testing.T) {
	withPush(t)
	f := &pushDeviceFakeStore{devices: map[string]*model.PushDevice{}}
	_, err := PutUserPushDevice(pushDeviceCtx(f, &model.User{ID: 1}), &PutUserPushDeviceInput{Body: PushDeviceBody{Token: "fGx_9QaHun4MxP5ego-Kwt", Platform: model.PushPlatformIOS}})
	assert.Equal(t, http.StatusUnprocessableEntity, watchStatus(t, err))
	assert.Empty(t, f.devices)
}
