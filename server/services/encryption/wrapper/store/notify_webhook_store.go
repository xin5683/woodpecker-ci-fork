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
	"strconv"

	"codefloe.com/crowci/crow/v7/server/model"
	"codefloe.com/crowci/crow/v7/server/services/encryption/types"
)

// Notification webhooks keep their URL and signing secret encrypted. The
// associated data binds each value to its column and to the webhook's owner,
// which is known before the webhook is stored, so a value copied to another
// row or column does not decrypt.

func (c *CompositeEncryptedStore) NotifyWebhookCreate(w *model.NotifyWebhook) error {
	stored := *w
	if err := encryptNotifyWebhook(c.encryption, &stored); err != nil {
		return err
	}
	if err := c.baseStore.NotifyWebhookCreate(&stored); err != nil {
		return err
	}
	w.ID, w.Created, w.Updated = stored.ID, stored.Created, stored.Updated
	return nil
}

func (c *CompositeEncryptedStore) NotifyWebhookGet(id int64) (*model.NotifyWebhook, error) {
	w, err := c.baseStore.NotifyWebhookGet(id)
	if err != nil {
		return nil, err
	}
	return w, decryptNotifyWebhook(c.encryption, w)
}

func (c *CompositeEncryptedStore) NotifyWebhookUpdate(w *model.NotifyWebhook) error {
	stored := *w
	if err := encryptNotifyWebhook(c.encryption, &stored); err != nil {
		return err
	}
	if err := c.baseStore.NotifyWebhookUpdate(&stored); err != nil {
		return err
	}
	w.Updated = stored.Updated
	return nil
}

func (c *CompositeEncryptedStore) NotifyWebhookSetDelivery(id, at int64, status int, errMsg string) error {
	return c.baseStore.NotifyWebhookSetDelivery(id, at, status, errMsg)
}

func (c *CompositeEncryptedStore) NotifyWebhookClaimSend(id int64, key string) (bool, error) {
	return c.baseStore.NotifyWebhookClaimSend(id, key)
}

func (c *CompositeEncryptedStore) NotifyWebhookDelete(id int64) error {
	return c.baseStore.NotifyWebhookDelete(id)
}

func (c *CompositeEncryptedStore) NotifyWebhookListRepo(repoID int64) ([]*model.NotifyWebhook, error) {
	return c.decryptNotifyWebhooks(c.baseStore.NotifyWebhookListRepo(repoID))
}

func (c *CompositeEncryptedStore) NotifyWebhookListOrg(orgID int64) ([]*model.NotifyWebhook, error) {
	return c.decryptNotifyWebhooks(c.baseStore.NotifyWebhookListOrg(orgID))
}

func (c *CompositeEncryptedStore) NotifyWebhookListForRepo(repo *model.Repo) ([]*model.NotifyWebhook, error) {
	return c.decryptNotifyWebhooks(c.baseStore.NotifyWebhookListForRepo(repo))
}

func (c *CompositeEncryptedStore) NotifyWebhookListAll() ([]*model.NotifyWebhook, error) {
	return c.decryptNotifyWebhooks(c.baseStore.NotifyWebhookListAll())
}

func (c *CompositeEncryptedStore) decryptNotifyWebhooks(hooks []*model.NotifyWebhook, err error) ([]*model.NotifyWebhook, error) {
	if err != nil {
		return nil, err
	}
	for _, w := range hooks {
		if err := decryptNotifyWebhook(c.encryption, w); err != nil {
			return nil, err
		}
	}
	return hooks, nil
}

func notifyWebhookAssociatedData(w *model.NotifyWebhook, field string) string {
	return "notify-webhook-" + field + "-" + strconv.FormatInt(w.OrgID, 10) + "-" + strconv.FormatInt(w.RepoID, 10)
}

func encryptNotifyWebhook(service types.EncryptionService, w *model.NotifyWebhook) error {
	if service == nil {
		return nil
	}
	for field, value := range map[string]*string{"url": &w.URL, "secret": &w.Secret} {
		if *value == "" {
			continue
		}
		encrypted, err := service.Encrypt(*value, notifyWebhookAssociatedData(w, field))
		if err != nil {
			return fmt.Errorf("failed to encrypt the %s of notification webhook %d: %w", field, w.ID, err)
		}
		*value = encrypted
	}
	return nil
}

func decryptNotifyWebhook(service types.EncryptionService, w *model.NotifyWebhook) error {
	if service == nil {
		return nil
	}
	for field, value := range map[string]*string{"url": &w.URL, "secret": &w.Secret} {
		if *value == "" {
			continue
		}
		decrypted, err := service.Decrypt(*value, notifyWebhookAssociatedData(w, field))
		if err != nil {
			return fmt.Errorf("failed to decrypt the %s of notification webhook %d: %w", field, w.ID, err)
		}
		*value = decrypted
	}
	return nil
}

// enableNotifyWebhooks encrypts the webhook URLs and secrets that are still in
// plaintext.
func (c *CompositeEncryptedStore) enableNotifyWebhooks() error {
	hooks, err := c.baseStore.NotifyWebhookListAll()
	if err != nil {
		return fmt.Errorf("failed to list notification webhooks: %w", err)
	}
	changed := 0
	for _, w := range hooks {
		url, err := encryptIfPlaintext(c.encryption, &w.URL, notifyWebhookAssociatedData(w, "url"))
		if err != nil {
			return fmt.Errorf("failed to encrypt the url of notification webhook %d: %w", w.ID, err)
		}
		secret, err := encryptIfPlaintext(c.encryption, &w.Secret, notifyWebhookAssociatedData(w, "secret"))
		if err != nil {
			return fmt.Errorf("failed to encrypt the secret of notification webhook %d: %w", w.ID, err)
		}
		if !url && !secret {
			continue
		}
		if err := c.baseStore.NotifyWebhookUpdate(w); err != nil {
			return err
		}
		changed++
	}
	logEncryptedOnEnable("notification webhook", changed, len(hooks))
	return nil
}

// reencryptNotifyWebhooks rewrites every webhook URL and secret from one
// encryption to another; from nil means they are stored in plaintext.
func (c *CompositeEncryptedStore) reencryptNotifyWebhooks(from, to types.EncryptionService) error {
	hooks, err := c.baseStore.NotifyWebhookListAll()
	if err != nil {
		return fmt.Errorf("failed to list notification webhooks: %w", err)
	}
	for _, w := range hooks {
		if err := decryptNotifyWebhook(from, w); err != nil {
			return err
		}
		if err := encryptNotifyWebhook(to, w); err != nil {
			return err
		}
		if err := c.baseStore.NotifyWebhookUpdate(w); err != nil {
			return err
		}
	}
	return nil
}
