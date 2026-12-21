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
	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/server/services/encryption/types"
)

// Enabling encryption has to be safe to repeat. The Tink service enables it
// again on startup when it finds a single value that does not decrypt, for
// example after an interrupted first run, and by then most values are
// encrypted already. Encrypting those a second time would make every read
// return ciphertext. So enabling encrypts only the values that do not decrypt
// with the current service yet, and stores only the records that changed.

// encryptIfPlaintext encrypts *value unless it is empty or already decrypts
// with service under associatedData. It reports whether *value changed.
//
// A value that does not decrypt is taken as plaintext, as the startup check
// does. Authenticated encryption makes it practically impossible for a
// plaintext value to decrypt by chance.
func encryptIfPlaintext(service types.EncryptionService, value *string, associatedData string) (bool, error) {
	if service == nil || *value == "" {
		return false, nil
	}
	if _, err := service.Decrypt(*value, associatedData); err == nil {
		return false, nil
	}
	encrypted, err := service.Encrypt(*value, associatedData)
	if err != nil {
		return false, err
	}
	if encrypted == *value {
		// The service does not encrypt.
		return false, nil
	}
	*value = encrypted
	return true, nil
}

// logEncryptedOnEnable reports how many records of a kind enabling encryption
// changed, so a repeated run that found plaintext left behind is visible.
func logEncryptedOnEnable(kind string, changed, total int) {
	log.Info().Int("encrypted", changed).Int("total", total).Str("kind", kind).Msg("encrypted values stored in plaintext")
}
