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

package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/encryption/types"
)

// Integration configs hold the credentials of an external secret store, so
// they are stored encrypted like secrets. The associated data binds the
// ciphertext to the integration's ID, so a config copied to another row does
// not decrypt, while moving an integration to another owner keeps it readable.
//
// A config is a JSON object in plaintext and base64 once encrypted, so a value
// that starts with "{" is a config written before encryption covered
// integrations. Reads accept such a value as it is, and
// EncryptPlaintextIntegrations rewrites it encrypted at startup.
//
// A config that does not decrypt, for example because its key was removed
// from the keyset, does not fail the read: the integration comes back with an
// empty config and ConfigUnreadable set. Lists and the other integrations keep
// working, the integration can still be deleted, and using it fails.

func (c *CompositeEncryptedStore) IntegrationFind(id int64) (*model.Integration, error) {
	integration, err := c.baseStore.IntegrationFind(id)
	if err != nil {
		return nil, err
	}
	readIntegration(c.encryption, integration)
	return integration, nil
}

func (c *CompositeEncryptedStore) IntegrationFindByName(userID int64, name string) (*model.Integration, error) {
	integration, err := c.baseStore.IntegrationFindByName(userID, name)
	if err != nil {
		return nil, err
	}
	readIntegration(c.encryption, integration)
	return integration, nil
}

func (c *CompositeEncryptedStore) IntegrationList(userID int64, opts *model.ListOptions) ([]*model.Integration, error) {
	return c.readIntegrations(c.baseStore.IntegrationList(userID, opts))
}

func (c *CompositeEncryptedStore) IntegrationListAll(opts *model.ListOptions) ([]*model.Integration, error) {
	return c.readIntegrations(c.baseStore.IntegrationListAll(opts))
}

func (c *CompositeEncryptedStore) IntegrationListAccessible(userID int64, orgIDs []int64, repoIDs []int64, opts *model.ListOptions) ([]*model.Integration, error) {
	return c.readIntegrations(c.baseStore.IntegrationListAccessible(userID, orgIDs, repoIDs, opts))
}

// IntegrationCreate stores the integration without its name and config first,
// because the ciphertext is bound to the ID the insert assigns, then writes
// the name and the encrypted config. If that fails, the incomplete row is
// removed again. A reference by name cannot match the row before the second
// write, so the integration is not usable before it is complete.
func (c *CompositeEncryptedStore) IntegrationCreate(integration *model.Integration) error {
	placeholder := *integration
	placeholder.Name = ""
	placeholder.Config = ""
	if err := c.baseStore.IntegrationCreate(&placeholder); err != nil {
		return err
	}

	stored := *integration
	stored.ID = placeholder.ID
	stored.CreatedAt, stored.UpdatedAt = placeholder.CreatedAt, placeholder.UpdatedAt
	stored.AllowedUserIDs, stored.AllowedOrgIDs, stored.AllowedRepoIDs = placeholder.AllowedUserIDs, placeholder.AllowedOrgIDs, placeholder.AllowedRepoIDs

	err := encryptIntegration(c.encryption, &stored)
	if err == nil {
		err = c.baseStore.IntegrationUpdate(&stored)
	}
	if err != nil {
		if deleteErr := c.baseStore.IntegrationDelete(&placeholder); deleteErr != nil {
			return errors.Join(err, fmt.Errorf("failed to remove the incomplete integration %d: %w", placeholder.ID, deleteErr))
		}
		return err
	}

	integration.ID = stored.ID
	integration.CreatedAt, integration.UpdatedAt = stored.CreatedAt, stored.UpdatedAt
	integration.AllowedUserIDs, integration.AllowedOrgIDs, integration.AllowedRepoIDs = stored.AllowedUserIDs, stored.AllowedOrgIDs, stored.AllowedRepoIDs
	return nil
}

func (c *CompositeEncryptedStore) IntegrationUpdate(integration *model.Integration) error {
	if integration.ConfigUnreadable && integration.Config == "" {
		// Writing the row would replace the stored ciphertext with nothing.
		return fmt.Errorf("%w: the config of integration %d cannot be decrypted, save a complete config", model.ErrIntegrationConfigInvalid, integration.ID)
	}
	stored := *integration
	if err := encryptIntegration(c.encryption, &stored); err != nil {
		return err
	}
	if err := c.baseStore.IntegrationUpdate(&stored); err != nil {
		return err
	}
	integration.UpdatedAt = stored.UpdatedAt
	integration.ConfigUnreadable = false
	return nil
}

func (c *CompositeEncryptedStore) IntegrationUpdateConfig(id int64, config string) error {
	encrypted := &model.Integration{ID: id, Config: config}
	if err := encryptIntegration(c.encryption, encrypted); err != nil {
		return err
	}
	return c.baseStore.IntegrationUpdateConfig(id, encrypted.Config)
}

func (c *CompositeEncryptedStore) IntegrationDelete(integration *model.Integration) error {
	return c.baseStore.IntegrationDelete(integration)
}

// EncryptPlaintextIntegrations encrypts every integration config still stored
// in plaintext. It covers configs written before integrations were encrypted
// on an instance that already had encryption enabled, and does nothing when
// encryption is off. It writes only the config column, so it does not undo a
// concurrent change to another field.
func (c *CompositeEncryptedStore) EncryptPlaintextIntegrations() error {
	if c.encryption == nil {
		return nil
	}
	integrations, err := c.baseStore.IntegrationListAll(nil)
	if err != nil {
		return fmt.Errorf("failed to list integrations: %w", err)
	}
	encrypted := 0
	for _, integration := range integrations {
		if !isPlaintextIntegrationConfig(integration.Config) {
			continue
		}
		plaintext := integration.Config
		if err := encryptIntegration(c.encryption, integration); err != nil {
			return err
		}
		if integration.Config == plaintext {
			// The service does not encrypt, so encryption is off.
			return nil
		}
		if err := c.baseStore.IntegrationUpdateConfig(integration.ID, integration.Config); err != nil {
			return fmt.Errorf("failed to store the encrypted config of integration %d: %w", integration.ID, err)
		}
		encrypted++
	}
	if encrypted > 0 {
		log.Info().Int("count", encrypted).Msg("encrypted integration configs stored in plaintext")
	}
	return nil
}

func (c *CompositeEncryptedStore) readIntegrations(integrations []*model.Integration, err error) ([]*model.Integration, error) {
	if err != nil {
		return nil, err
	}
	for _, integration := range integrations {
		readIntegration(c.encryption, integration)
	}
	return integrations, nil
}

// readIntegration decrypts the config of an integration read from the store.
// A config that does not decrypt is logged and cleared, and the integration is
// marked with ConfigUnreadable.
func readIntegration(service types.EncryptionService, integration *model.Integration) {
	if err := decryptIntegration(service, integration); err != nil {
		log.Error().Err(err).Int64("integration_id", integration.ID).Str("integration", integration.Name).
			Msg("integration config cannot be decrypted, the integration is unusable until its config is saved again")
		integration.Config = ""
		integration.ConfigUnreadable = true
	}
}

func isPlaintextIntegrationConfig(config string) bool {
	return strings.HasPrefix(strings.TrimSpace(config), "{")
}

func integrationAssociatedData(integration *model.Integration) string {
	return "integration-config-" + strconv.FormatInt(integration.ID, 10)
}

func encryptIntegration(service types.EncryptionService, integration *model.Integration) error {
	if service == nil || integration.Config == "" {
		return nil
	}
	encrypted, err := service.Encrypt(integration.Config, integrationAssociatedData(integration))
	if err != nil {
		return fmt.Errorf("failed to encrypt the config of integration %d: %w", integration.ID, err)
	}
	integration.Config = encrypted
	return nil
}

func decryptIntegration(service types.EncryptionService, integration *model.Integration) error {
	if service == nil || integration.Config == "" || isPlaintextIntegrationConfig(integration.Config) {
		return nil
	}
	decrypted, err := service.Decrypt(integration.Config, integrationAssociatedData(integration))
	if err != nil {
		return fmt.Errorf("failed to decrypt the config of integration %d: %w", integration.ID, err)
	}
	integration.Config = decrypted
	return nil
}

// reencryptIntegrations rewrites every integration config from one encryption
// to another; from nil means they are stored in plaintext. A config still in
// plaintext is read as it is, so enabling encryption a second time does not
// encrypt a config twice. A config that does not decrypt is left as it is,
// since it cannot be recovered with the keys at hand anyway. Only the config
// column is written, so a concurrent change to another field is kept.
func (c *CompositeEncryptedStore) reencryptIntegrations(from, to types.EncryptionService) error {
	integrations, err := c.baseStore.IntegrationListAll(nil)
	if err != nil {
		return fmt.Errorf("failed to list integrations: %w", err)
	}
	for _, integration := range integrations {
		if integration.Config == "" {
			continue
		}
		if err := decryptIntegration(from, integration); err != nil {
			log.Error().Err(err).Int64("integration_id", integration.ID).Str("integration", integration.Name).
				Msg("integration config cannot be decrypted, leaving it as it is")
			continue
		}
		if err := encryptIntegration(to, integration); err != nil {
			return err
		}
		if err := c.baseStore.IntegrationUpdateConfig(integration.ID, integration.Config); err != nil {
			return fmt.Errorf("failed to store the config of integration %d: %w", integration.ID, err)
		}
	}
	return nil
}
