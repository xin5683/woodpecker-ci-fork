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

package datastore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
)

func TestPushDeviceRegister(t *testing.T) {
	store, closer := newTestStore(t, new(model.PushDevice))
	defer closer()

	d := &model.PushDevice{UserID: 1, Token: "aa11", Platform: model.PushPlatformIOS, Name: "phone"}
	require.NoError(t, store.PushDeviceRegister(d))
	assert.NotZero(t, d.ID)
	assert.NotZero(t, d.Created)
	created := d.Created

	// Registering again refreshes the row instead of adding one.
	again := &model.PushDevice{UserID: 1, Token: "aa11", Platform: model.PushPlatformIOS, Name: "renamed"}
	require.NoError(t, store.PushDeviceRegister(again))
	assert.Equal(t, d.ID, again.ID)
	assert.Equal(t, created, again.Created)

	devices, err := store.PushDeviceListByUser(1)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, "renamed", devices[0].Name)
	assert.Equal(t, model.PushPlatformIOS, devices[0].Platform)

	// The same token registered by another user moves to that user.
	moved := &model.PushDevice{UserID: 2, Token: "aa11", Platform: model.PushPlatformIOS}
	require.NoError(t, store.PushDeviceRegister(moved))
	assert.Equal(t, d.ID, moved.ID)
	devices, err = store.PushDeviceListByUser(1)
	require.NoError(t, err)
	assert.Empty(t, devices)
	devices, err = store.PushDeviceListByUser(2)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Empty(t, devices[0].Name)
}

func TestPushDeviceDelete(t *testing.T) {
	store, closer := newTestStore(t, new(model.PushDevice))
	defer closer()

	require.NoError(t, store.PushDeviceRegister(&model.PushDevice{UserID: 1, Token: "aa11", Platform: model.PushPlatformIOS}))
	require.NoError(t, store.PushDeviceRegister(&model.PushDevice{UserID: 1, Token: "bb22", Platform: model.PushPlatformIOS}))
	require.NoError(t, store.PushDeviceRegister(&model.PushDevice{UserID: 2, Token: "cc33", Platform: model.PushPlatformIOS}))

	// Another user's token is left alone, and an unknown token is no error.
	require.NoError(t, store.PushDeviceDelete(1, "cc33"))
	require.NoError(t, store.PushDeviceDelete(1, "unknown"))
	devices, err := store.PushDeviceListByUser(2)
	require.NoError(t, err)
	assert.Len(t, devices, 1)

	require.NoError(t, store.PushDeviceDelete(1, "aa11"))
	devices, err = store.PushDeviceListByUser(1)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, "bb22", devices[0].Token)

	ids, err := store.PushDeviceUserIDs()
	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, ids)

	require.NoError(t, store.PushDeviceDeleteToken("cc33"))
	require.NoError(t, store.PushDeviceDeleteToken("cc33"))
	ids, err = store.PushDeviceUserIDs()
	require.NoError(t, err)
	assert.Equal(t, []int64{1}, ids)
}

func TestPushDeviceDeletedWithUser(t *testing.T) {
	store, closer := newTestStore(t, new(model.User), new(model.Org), new(model.Secret), new(model.Repo), new(model.Perm),
		new(model.UserForge), new(model.UserIdentity), new(model.PipelineWatch), new(model.WatchWorkflowState),
		new(model.NotifyWebhook), new(model.PushDevice))
	defer closer()

	user := &model.User{Login: "joe", Hash: "hash-joe", Email: "joe@example.com"}
	require.NoError(t, store.CreateUser(user))
	other := &model.User{Login: "jane", Hash: "hash-jane", Email: "jane@example.com"}
	require.NoError(t, store.CreateUser(other))
	require.NoError(t, store.PushDeviceRegister(&model.PushDevice{UserID: user.ID, Token: "aa11", Platform: model.PushPlatformIOS}))
	require.NoError(t, store.PushDeviceRegister(&model.PushDevice{UserID: other.ID, Token: "bb22", Platform: model.PushPlatformIOS}))

	require.NoError(t, store.DeleteUser(user))

	ids, err := store.PushDeviceUserIDs()
	require.NoError(t, err)
	assert.Equal(t, []int64{other.ID}, ids)
}
