// Copyright 2025 Crow Authors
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

package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/server/model"
	encryption_mocks "codefloe.com/crowci/crow/v7/server/services/encryption/types/mocks"
	"codefloe.com/crowci/crow/v7/server/store"
	store_mocks "codefloe.com/crowci/crow/v7/server/store/mocks"
)

func setupCompositeStore(t *testing.T) (*CompositeEncryptedStore, *store_mocks.MockStore, *encryption_mocks.MockEncryptionService) {
	t.Helper()

	mockStore := store_mocks.NewMockStore(t)
	mockEncryption := encryption_mocks.NewMockEncryptionService(t)

	secretWrapper := NewSecretStore(mockStore)
	registryWrapper := NewRegistryStore(mockStore)
	userWrapper := NewUserStore(mockStore)
	forgeWrapper := NewForgeStore(mockStore)
	userForgeWrapper := NewUserForgeStore(mockStore)

	composite := NewCompositeStore(mockStore, secretWrapper, registryWrapper, userWrapper, forgeWrapper, userForgeWrapper)

	err := composite.SetEncryptionService(mockEncryption)
	require.NoError(t, err)

	return composite, mockStore, mockEncryption
}

func TestCompositeStore_ImplementsStoreInterface(t *testing.T) {
	mockStore := store_mocks.NewMockStore(t)

	secretWrapper := NewSecretStore(mockStore)
	registryWrapper := NewRegistryStore(mockStore)
	userWrapper := NewUserStore(mockStore)
	forgeWrapper := NewForgeStore(mockStore)
	userForgeWrapper := NewUserForgeStore(mockStore)

	composite := NewCompositeStore(mockStore, secretWrapper, registryWrapper, userWrapper, forgeWrapper, userForgeWrapper)

	// Verify it implements store.Store
	var _ store.Store = composite
}

func TestCompositeStore_SetEncryptionServiceTwice(t *testing.T) {
	mockStore := store_mocks.NewMockStore(t)
	mockEncryption := encryption_mocks.NewMockEncryptionService(t)

	secretWrapper := NewSecretStore(mockStore)
	registryWrapper := NewRegistryStore(mockStore)
	userWrapper := NewUserStore(mockStore)
	forgeWrapper := NewForgeStore(mockStore)
	userForgeWrapper := NewUserForgeStore(mockStore)

	composite := NewCompositeStore(mockStore, secretWrapper, registryWrapper, userWrapper, forgeWrapper, userForgeWrapper)

	err := composite.SetEncryptionService(mockEncryption)
	require.NoError(t, err)

	// Setting encryption service twice should fail
	err = composite.SetEncryptionService(mockEncryption)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "more than once")
}

func TestCompositeStore_SecretOperations(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("SecretFind", func(t *testing.T) {
		repo := &model.Repo{ID: 1}
		secret := &model.Secret{ID: 1, Name: "test", Value: "encrypted"}

		mockStore.On("SecretFind", repo, "test").Return(secret, nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "1").Return("decrypted", nil).Once()

		result, err := composite.SecretFind(repo, "test")
		require.NoError(t, err)
		assert.Equal(t, "decrypted", result.Value)
	})

	t.Run("SecretCreate", func(t *testing.T) {
		secret := &model.Secret{Name: "new", Value: "plain"}

		mockStore.On("SecretCreate", mock.AnythingOfType("*model.Secret")).Run(func(args mock.Arguments) {
			s, ok := args.Get(0).(*model.Secret)
			require.True(t, ok)
			s.ID = 2
		}).Return(nil).Once()
		mockEncryption.On("Encrypt", "plain", "2").Return("encrypted", nil).Once()
		mockStore.On("SecretUpdate", mock.Anything).Return(nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "2").Return("plain", nil).Once()

		err := composite.SecretCreate(secret)
		require.NoError(t, err)
		assert.Equal(t, int64(2), secret.ID)
	})
}

func TestCompositeStore_RegistryOperations(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("RegistryFind", func(t *testing.T) {
		repo := &model.Repo{ID: 1}
		registry := &model.Registry{ID: 1, Address: "docker.io", Password: "encrypted"}

		mockStore.On("RegistryFind", repo, "docker.io").Return(registry, nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "1").Return("decrypted", nil).Once()

		result, err := composite.RegistryFind(repo, "docker.io")
		require.NoError(t, err)
		assert.Equal(t, "decrypted", result.Password)
	})

	t.Run("RegistryCreate", func(t *testing.T) {
		registry := &model.Registry{Address: "gcr.io", Password: "plain"}

		mockStore.On("RegistryCreate", mock.AnythingOfType("*model.Registry")).Run(func(args mock.Arguments) {
			r, ok := args.Get(0).(*model.Registry)
			require.True(t, ok)
			r.ID = 2
		}).Return(nil).Once()
		mockEncryption.On("Encrypt", "plain", "2").Return("encrypted", nil).Once()
		mockStore.On("RegistryUpdate", mock.Anything).Return(nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "2").Return("plain", nil).Once()

		err := composite.RegistryCreate(registry)
		require.NoError(t, err)
		assert.Equal(t, int64(2), registry.ID)
	})
}

func TestCompositeStore_UserOperations(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("GetUser", func(t *testing.T) {
		user := &model.User{ID: 1, Login: "test", AccessToken: "encrypted-access", RefreshToken: "encrypted-refresh"}

		mockStore.On("GetUser", int64(1)).Return(user, nil).Once()
		mockEncryption.On("Decrypt", "encrypted-access", "1:access").Return("decrypted-access", nil).Once()
		mockEncryption.On("Decrypt", "encrypted-refresh", "1:refresh").Return("decrypted-refresh", nil).Once()

		result, err := composite.GetUser(1)
		require.NoError(t, err)
		assert.Equal(t, "decrypted-access", result.AccessToken)
		assert.Equal(t, "decrypted-refresh", result.RefreshToken)
	})

	t.Run("CreateUser", func(t *testing.T) {
		user := &model.User{Login: "newuser", AccessToken: "plain-access", RefreshToken: "plain-refresh"}

		mockStore.On("CreateUser", mock.AnythingOfType("*model.User")).Run(func(args mock.Arguments) {
			u, ok := args.Get(0).(*model.User)
			require.True(t, ok)
			u.ID = 2
		}).Return(nil).Once()
		mockEncryption.On("Encrypt", "plain-access", "2:access").Return("encrypted-access", nil).Once()
		mockEncryption.On("Encrypt", "plain-refresh", "2:refresh").Return("encrypted-refresh", nil).Once()
		mockStore.On("UpdateUser", mock.Anything).Return(nil).Once()
		mockEncryption.On("Decrypt", "encrypted-access", "2:access").Return("plain-access", nil).Once()
		mockEncryption.On("Decrypt", "encrypted-refresh", "2:refresh").Return("plain-refresh", nil).Once()

		err := composite.CreateUser(user)
		require.NoError(t, err)
		assert.Equal(t, int64(2), user.ID)
	})
}

func TestCompositeStore_ForgeOperations(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("ForgeGet", func(t *testing.T) {
		forge := &model.Forge{ID: 1, Type: "github", ClientSecret: "encrypted"}

		mockStore.On("ForgeGet", int64(1)).Return(forge, nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "1").Return("decrypted", nil).Once()

		result, err := composite.ForgeGet(1)
		require.NoError(t, err)
		assert.Equal(t, "decrypted", result.ClientSecret)
	})

	t.Run("ForgeCreate", func(t *testing.T) {
		forge := &model.Forge{Type: "gitlab", ClientSecret: "plain"}

		mockStore.On("ForgeCreate", mock.AnythingOfType("*model.Forge")).Run(func(args mock.Arguments) {
			f, ok := args.Get(0).(*model.Forge)
			require.True(t, ok)
			f.ID = 2
		}).Return(nil).Once()
		mockEncryption.On("Encrypt", "plain", "2").Return("encrypted", nil).Once()
		mockStore.On("ForgeUpdate", mock.Anything).Return(nil).Once()
		mockEncryption.On("Decrypt", "encrypted", "2").Return("plain", nil).Once()

		err := composite.ForgeCreate(forge)
		require.NoError(t, err)
		assert.Equal(t, int64(2), forge.ID)
	})
}

func TestCompositeStore_UserSecretList(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	secrets := []*model.Secret{
		{ID: 1, Name: "secret1", Value: "encrypted1"},
		{ID: 2, Name: "secret2", Value: "encrypted2"},
	}

	mockStore.On("UserSecretList", []int64{1, 2}, []int64{3, 4}, true, "search", mock.Anything).Return(secrets, nil)
	mockEncryption.On("Decrypt", "encrypted1", "1").Return("decrypted1", nil)
	mockEncryption.On("Decrypt", "encrypted2", "2").Return("decrypted2", nil)

	result, err := composite.UserSecretList([]int64{1, 2}, []int64{3, 4}, true, "search", nil)
	require.NoError(t, err)
	require.Len(t, result, 2)
	assert.Equal(t, "decrypted1", result[0].Value)
	assert.Equal(t, "decrypted2", result[1].Value)
}

func TestCompositeStore_PassthroughOperations(t *testing.T) {
	composite, mockStore, _ := setupCompositeStore(t)

	t.Run("GetRepo", func(t *testing.T) {
		repo := &model.Repo{ID: 1, Name: "test-repo"}
		mockStore.On("GetRepo", int64(1)).Return(repo, nil).Once()

		result, err := composite.GetRepo(1)
		require.NoError(t, err)
		assert.Equal(t, "test-repo", result.Name)
	})

	t.Run("Ping", func(t *testing.T) {
		mockStore.On("Ping").Return(nil).Once()

		err := composite.Ping()
		require.NoError(t, err)
	})

	t.Run("GetRepoCount", func(t *testing.T) {
		mockStore.On("GetRepoCount").Return(int64(42), nil).Once()

		count, err := composite.GetRepoCount()
		require.NoError(t, err)
		assert.Equal(t, int64(42), count)
	})
}

func TestCompositeStore_BuildCacheBucketSecret(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("create stores the secret encrypted and keeps the plaintext for the caller", func(t *testing.T) {
		bucket := &model.BuildCacheBucket{OrgID: 7, Endpoint: "s3.example.com", Bucket: "cache", SecretKey: "plain"}
		mockEncryption.On("Encrypt", "plain", "build-cache-bucket-7").Return("cipher", nil).Once()
		mockStore.On("BuildCacheBucketCreate", mock.MatchedBy(func(b *model.BuildCacheBucket) bool {
			b.ID = 3
			return b.SecretKey == "cipher"
		})).Return(nil).Once()

		require.NoError(t, composite.BuildCacheBucketCreate(bucket))
		assert.Equal(t, int64(3), bucket.ID)
		assert.Equal(t, "plain", bucket.SecretKey)
	})

	t.Run("find decrypts", func(t *testing.T) {
		mockStore.On("BuildCacheBucketFind", int64(7)).Return(&model.BuildCacheBucket{ID: 3, OrgID: 7, SecretKey: "cipher"}, nil).Once()
		mockEncryption.On("Decrypt", "cipher", "build-cache-bucket-7").Return("plain", nil).Once()

		bucket, err := composite.BuildCacheBucketFind(7)
		require.NoError(t, err)
		assert.Equal(t, "plain", bucket.SecretKey)
	})

	t.Run("an empty secret is not encrypted", func(t *testing.T) {
		mockStore.On("BuildCacheBucketUpdate", mock.MatchedBy(func(b *model.BuildCacheBucket) bool {
			return b.SecretKey == ""
		})).Return(nil).Once()
		require.NoError(t, composite.BuildCacheBucketUpdate(&model.BuildCacheBucket{ID: 3, OrgID: 7}))
	})

	t.Run("migrating re-encrypts with the new service", func(t *testing.T) {
		next := encryption_mocks.NewMockEncryptionService(t)
		mockStore.On("BuildCacheBucketList").Return([]*model.BuildCacheBucket{{ID: 3, OrgID: 7, SecretKey: "cipher"}}, nil).Once()
		mockEncryption.On("Decrypt", "cipher", "build-cache-bucket-7").Return("plain", nil).Once()
		next.On("Encrypt", "plain", "build-cache-bucket-7").Return("cipher2", nil).Once()
		mockStore.On("BuildCacheBucketUpdate", mock.MatchedBy(func(b *model.BuildCacheBucket) bool {
			return b.SecretKey == "cipher2"
		})).Return(nil).Once()

		require.NoError(t, composite.reencryptBuckets(mockEncryption, next))
	})
}

func TestCompositeStore_NotifyWebhookSecrets(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("create stores the URL and secret encrypted and keeps the plaintext for the caller", func(t *testing.T) {
		hook := &model.NotifyWebhook{RepoID: 9, URL: "https://hook", Secret: "s"}
		mockEncryption.On("Encrypt", "https://hook", "notify-webhook-url-0-9").Return("url-cipher", nil).Once()
		mockEncryption.On("Encrypt", "s", "notify-webhook-secret-0-9").Return("secret-cipher", nil).Once()
		mockStore.On("NotifyWebhookCreate", mock.MatchedBy(func(w *model.NotifyWebhook) bool {
			w.ID, w.Created = 4, 100
			return w.URL == "url-cipher" && w.Secret == "secret-cipher"
		})).Return(nil).Once()

		require.NoError(t, composite.NotifyWebhookCreate(hook))
		assert.Equal(t, int64(4), hook.ID)
		assert.Equal(t, int64(100), hook.Created)
		assert.Equal(t, "https://hook", hook.URL)
		assert.Equal(t, "s", hook.Secret)
	})

	t.Run("list decrypts and skips an empty secret", func(t *testing.T) {
		mockStore.On("NotifyWebhookListForRepo", mock.Anything).Return([]*model.NotifyWebhook{{ID: 4, OrgID: 1, URL: "url-cipher"}}, nil).Once()
		mockEncryption.On("Decrypt", "url-cipher", "notify-webhook-url-1-0").Return("https://hook", nil).Once()

		hooks, err := composite.NotifyWebhookListForRepo(&model.Repo{ID: 9, OrgID: 1})
		require.NoError(t, err)
		require.Len(t, hooks, 1)
		assert.Equal(t, "https://hook", hooks[0].URL)
		assert.Empty(t, hooks[0].Secret)
	})

	t.Run("migrating re-encrypts with the new service", func(t *testing.T) {
		next := encryption_mocks.NewMockEncryptionService(t)
		mockStore.On("NotifyWebhookListAll").Return([]*model.NotifyWebhook{{ID: 4, RepoID: 9, URL: "url-cipher"}}, nil).Once()
		mockEncryption.On("Decrypt", "url-cipher", "notify-webhook-url-0-9").Return("https://hook", nil).Once()
		next.On("Encrypt", "https://hook", "notify-webhook-url-0-9").Return("url-cipher2", nil).Once()
		mockStore.On("NotifyWebhookUpdate", mock.MatchedBy(func(w *model.NotifyWebhook) bool {
			return w.URL == "url-cipher2"
		})).Return(nil).Once()

		require.NoError(t, composite.reencryptNotifyWebhooks(mockEncryption, next))
	})
}

func TestCompositeStore_IntegrationConfig(t *testing.T) {
	composite, mockStore, mockEncryption := setupCompositeStore(t)

	t.Run("create inserts without name and config, then stores both with the config encrypted with the new ID", func(t *testing.T) {
		integration := &model.Integration{UserID: 3, Name: "vault", Config: `{"secret_id":"s"}`, IsActive: true}
		mockStore.On("IntegrationCreate", mock.MatchedBy(func(i *model.Integration) bool {
			if i.Config != "" || i.Name != "" {
				return false
			}
			i.ID, i.CreatedAt = 7, 100
			i.AllowedUserIDs = []int64{}
			return true
		})).Return(nil).Once()
		mockEncryption.On("Encrypt", `{"secret_id":"s"}`, "integration-config-7").Return("config-cipher", nil).Once()
		mockStore.On("IntegrationUpdate", mock.MatchedBy(func(i *model.Integration) bool {
			return i.ID == 7 && i.Name == "vault" && i.Config == "config-cipher" && i.IsActive && i.CreatedAt == 100
		})).Return(nil).Once()

		require.NoError(t, composite.IntegrationCreate(integration))
		assert.Equal(t, int64(7), integration.ID)
		assert.Equal(t, int64(100), integration.CreatedAt)
		assert.Equal(t, []int64{}, []int64(integration.AllowedUserIDs))
		assert.Equal(t, `{"secret_id":"s"}`, integration.Config)
	})

	t.Run("create removes the inserted row when encryption fails", func(t *testing.T) {
		integration := &model.Integration{UserID: 3, Name: "broken", Config: `{}`}
		mockStore.On("IntegrationCreate", mock.MatchedBy(func(i *model.Integration) bool {
			i.ID = 8
			return i.UserID == 3 && i.Name == ""
		})).Return(nil).Once()
		mockEncryption.On("Encrypt", `{}`, "integration-config-8").Return("", assert.AnError).Once()
		mockStore.On("IntegrationDelete", mock.MatchedBy(func(i *model.Integration) bool { return i.ID == 8 })).Return(nil).Once()

		require.ErrorIs(t, composite.IntegrationCreate(integration), assert.AnError)
	})

	t.Run("update stores the config encrypted and keeps the plaintext for the caller", func(t *testing.T) {
		integration := &model.Integration{ID: 7, Config: `{"secret_id":"t"}`}
		mockEncryption.On("Encrypt", `{"secret_id":"t"}`, "integration-config-7").Return("config-cipher2", nil).Once()
		mockStore.On("IntegrationUpdate", mock.MatchedBy(func(i *model.Integration) bool {
			return i.Config == "config-cipher2"
		})).Return(nil).Once()

		require.NoError(t, composite.IntegrationUpdate(integration))
		assert.Equal(t, `{"secret_id":"t"}`, integration.Config)
	})

	t.Run("update refuses to replace an unreadable config with nothing", func(t *testing.T) {
		err := composite.IntegrationUpdate(&model.Integration{ID: 7, ConfigUnreadable: true})
		require.ErrorIs(t, err, model.ErrIntegrationConfigInvalid)
	})

	t.Run("update with a new config clears the unreadable mark", func(t *testing.T) {
		integration := &model.Integration{ID: 7, Config: `{"secret_id":"u"}`, ConfigUnreadable: true}
		mockEncryption.On("Encrypt", `{"secret_id":"u"}`, "integration-config-7").Return("config-cipher3", nil).Once()
		mockStore.On("IntegrationUpdate", mock.MatchedBy(func(i *model.Integration) bool {
			return i.Config == "config-cipher3"
		})).Return(nil).Once()

		require.NoError(t, composite.IntegrationUpdate(integration))
		assert.False(t, integration.ConfigUnreadable)
	})

	t.Run("update config writes only the encrypted config", func(t *testing.T) {
		mockEncryption.On("Encrypt", `{"secret_id":"v"}`, "integration-config-7").Return("config-cipher4", nil).Once()
		mockStore.On("IntegrationUpdateConfig", int64(7), "config-cipher4").Return(nil).Once()

		require.NoError(t, composite.IntegrationUpdateConfig(7, `{"secret_id":"v"}`))
	})

	t.Run("reads decrypt an encrypted config, pass a plaintext one through and mark one that does not decrypt", func(t *testing.T) {
		mockStore.On("IntegrationListAll", mock.Anything).Return([]*model.Integration{
			{ID: 7, Config: "config-cipher"},
			{ID: 9, Config: `{"legacy":true}`},
			{ID: 10, Config: "copied-cipher"},
		}, nil).Once()
		mockEncryption.On("Decrypt", "config-cipher", "integration-config-7").Return(`{"secret_id":"s"}`, nil).Once()
		mockEncryption.On("Decrypt", "copied-cipher", "integration-config-10").Return("", assert.AnError).Once()

		list, err := composite.IntegrationListAll(nil)
		require.NoError(t, err)
		require.Len(t, list, 3)
		assert.Equal(t, `{"secret_id":"s"}`, list[0].Config)
		assert.False(t, list[0].ConfigUnreadable)
		assert.Equal(t, `{"legacy":true}`, list[1].Config)
		assert.Empty(t, list[2].Config)
		assert.True(t, list[2].ConfigUnreadable)
	})

	t.Run("find returns an integration whose config does not decrypt, marked as unreadable", func(t *testing.T) {
		mockStore.On("IntegrationFind", int64(7)).Return(&model.Integration{ID: 7, Config: "copied-cipher"}, nil).Once()
		mockEncryption.On("Decrypt", "copied-cipher", "integration-config-7").Return("", assert.AnError).Once()

		integration, err := composite.IntegrationFind(7)
		require.NoError(t, err)
		assert.Empty(t, integration.Config)
		assert.True(t, integration.ConfigUnreadable)
	})

	t.Run("startup encrypts only plaintext configs and writes only the config", func(t *testing.T) {
		mockStore.On("IntegrationListAll", mock.Anything).Return([]*model.Integration{
			{ID: 7, Config: "config-cipher"},
			{ID: 9, Config: `{"legacy":true}`},
		}, nil).Once()
		mockEncryption.On("Encrypt", `{"legacy":true}`, "integration-config-9").Return("legacy-cipher", nil).Once()
		mockStore.On("IntegrationUpdateConfig", int64(9), "legacy-cipher").Return(nil).Once()

		require.NoError(t, composite.EncryptPlaintextIntegrations())
	})

	t.Run("startup writes nothing when the service does not encrypt", func(t *testing.T) {
		mockStore.On("IntegrationListAll", mock.Anything).Return([]*model.Integration{{ID: 9, Config: `{"legacy":true}`}}, nil).Once()
		mockEncryption.On("Encrypt", `{"legacy":true}`, "integration-config-9").Return(`{"legacy":true}`, nil).Once()

		require.NoError(t, composite.EncryptPlaintextIntegrations())
	})

	t.Run("migrating re-encrypts with the new service and leaves a config that does not decrypt alone", func(t *testing.T) {
		next := encryption_mocks.NewMockEncryptionService(t)
		mockStore.On("IntegrationListAll", mock.Anything).Return([]*model.Integration{
			{ID: 7, Config: "config-cipher"},
			{ID: 9, Config: `{"legacy":true}`},
			{ID: 10, Config: "copied-cipher"},
			{ID: 11},
		}, nil).Once()
		mockEncryption.On("Decrypt", "config-cipher", "integration-config-7").Return(`{"secret_id":"s"}`, nil).Once()
		mockEncryption.On("Decrypt", "copied-cipher", "integration-config-10").Return("", assert.AnError).Once()
		next.On("Encrypt", `{"secret_id":"s"}`, "integration-config-7").Return("config-cipher2", nil).Once()
		next.On("Encrypt", `{"legacy":true}`, "integration-config-9").Return("legacy-cipher2", nil).Once()
		mockStore.On("IntegrationUpdateConfig", int64(7), "config-cipher2").Return(nil).Once()
		mockStore.On("IntegrationUpdateConfig", int64(9), "legacy-cipher2").Return(nil).Once()

		require.NoError(t, composite.reencryptIntegrations(mockEncryption, next))
	})
}
