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
	"fmt"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/encryption/types"
)

// The private keys that sign OIDC ID tokens are stored encrypted. The
// associated data binds each key to its key ID, so a value copied to another
// row does not decrypt.

func (c *CompositeEncryptedStore) IDTokenKeyList() ([]*model.IDTokenKey, error) {
	keys, err := c.baseStore.IDTokenKeyList()
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if err := decryptIDTokenKey(c.encryption, key); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

func (c *CompositeEncryptedStore) IDTokenKeyCreate(key *model.IDTokenKey) error {
	stored := *key
	if err := encryptIDTokenKey(c.encryption, &stored); err != nil {
		return err
	}
	if err := c.baseStore.IDTokenKeyCreate(&stored); err != nil {
		return err
	}
	key.ID = stored.ID
	return nil
}

func (c *CompositeEncryptedStore) IDTokenKeyUpdate(key *model.IDTokenKey) error {
	stored := *key
	if err := encryptIDTokenKey(c.encryption, &stored); err != nil {
		return err
	}
	return c.baseStore.IDTokenKeyUpdate(&stored)
}

func (c *CompositeEncryptedStore) IDTokenKeyDelete(id int64) error {
	return c.baseStore.IDTokenKeyDelete(id)
}

func idTokenKeyAssociatedData(key *model.IDTokenKey) string {
	return "id-token-key-" + key.KID
}

func encryptIDTokenKey(service types.EncryptionService, key *model.IDTokenKey) error {
	if service == nil || key.PrivateKey == "" {
		return nil
	}
	encrypted, err := service.Encrypt(key.PrivateKey, idTokenKeyAssociatedData(key))
	if err != nil {
		return fmt.Errorf("failed to encrypt ID token key %s: %w", key.KID, err)
	}
	key.PrivateKey = encrypted
	return nil
}

func decryptIDTokenKey(service types.EncryptionService, key *model.IDTokenKey) error {
	if service == nil || key.PrivateKey == "" {
		return nil
	}
	decrypted, err := service.Decrypt(key.PrivateKey, idTokenKeyAssociatedData(key))
	if err != nil {
		return fmt.Errorf("failed to decrypt ID token key %s: %w", key.KID, err)
	}
	key.PrivateKey = decrypted
	return nil
}

// enableIDTokenKeys encrypts the signing keys that are still in plaintext.
func (c *CompositeEncryptedStore) enableIDTokenKeys() error {
	keys, err := c.baseStore.IDTokenKeyList()
	if err != nil {
		return fmt.Errorf("failed to list ID token keys: %w", err)
	}
	changed := 0
	for _, key := range keys {
		encrypted, err := encryptIfPlaintext(c.encryption, &key.PrivateKey, idTokenKeyAssociatedData(key))
		if err != nil {
			return fmt.Errorf("failed to encrypt ID token key %s: %w", key.KID, err)
		}
		if !encrypted {
			continue
		}
		if err := c.baseStore.IDTokenKeyUpdate(key); err != nil {
			return err
		}
		changed++
	}
	logEncryptedOnEnable("ID token key", changed, len(keys))
	return nil
}

// reencryptIDTokenKeys rewrites every signing key from one encryption to
// another; from nil means they are stored in plaintext.
func (c *CompositeEncryptedStore) reencryptIDTokenKeys(from, to types.EncryptionService) error {
	keys, err := c.baseStore.IDTokenKeyList()
	if err != nil {
		return fmt.Errorf("failed to list ID token keys: %w", err)
	}
	for _, key := range keys {
		if err := decryptIDTokenKey(from, key); err != nil {
			return err
		}
		if err := encryptIDTokenKey(to, key); err != nil {
			return err
		}
		if err := c.baseStore.IDTokenKeyUpdate(key); err != nil {
			return err
		}
	}
	return nil
}
