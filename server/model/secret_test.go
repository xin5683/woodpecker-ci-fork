// Copyright 2018 Drone.IO Inc.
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

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizePEMValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "PEM key without trailing newline gets one added",
			input:    "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk=\n-----END OPENSSH PRIVATE KEY-----",
			expected: "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk=\n-----END OPENSSH PRIVATE KEY-----\n",
		},
		{
			name:     "PEM key with trailing newline is unchanged",
			input:    "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk=\n-----END OPENSSH PRIVATE KEY-----\n",
			expected: "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk=\n-----END OPENSSH PRIVATE KEY-----\n",
		},
		{
			name:     "PEM key with CRLF and no trailing newline",
			input:    "-----BEGIN RSA PRIVATE KEY-----\r\ndata\r\n-----END RSA PRIVATE KEY-----",
			expected: "-----BEGIN RSA PRIVATE KEY-----\r\ndata\r\n-----END RSA PRIVATE KEY-----\n",
		},
		{
			name:     "PEM key with trailing whitespace",
			input:    "-----BEGIN EC PRIVATE KEY-----\ndata\n-----END EC PRIVATE KEY-----  \n",
			expected: "-----BEGIN EC PRIVATE KEY-----\ndata\n-----END EC PRIVATE KEY-----\n",
		},
		{
			name:     "non-PEM value is unchanged",
			input:    "just-a-password",
			expected: "just-a-password",
		},
		{
			name:     "non-PEM value with newlines is unchanged",
			input:    "some\nmultiline\nvalue",
			expected: "some\nmultiline\nvalue",
		},
		{
			name:     "PEM certificate",
			input:    "-----BEGIN CERTIFICATE-----\ndata\n-----END CERTIFICATE-----",
			expected: "-----BEGIN CERTIFICATE-----\ndata\n-----END CERTIFICATE-----\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, normalizePEMValue(tt.input))
		})
	}
}

func TestSecretValidate(t *testing.T) {
	tests := []struct {
		s   Secret
		err bool
	}{
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"docker.io/library/mysql:latest", "alpine:latest", "localregistry.test:8443/mysql:latest", "localregistry.test:8443/library/mysql:latest", "docker.io/library/mysql", "alpine", "localregistry.test:8443/mysql", "localregistry.test:8443/library/mysql", "codefloe.com/crow-plugins/ansible:1.5.0", "codefloe.com/crow-plugins/ansible:v1.5.0-rc.1", "alpine:3.22"},
			},
			err: false,
		},
		{
			s: Secret{
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"docker.io/library/mysql:latest", "alpine:latest", "localregistry.test:8443/mysql:latest", "localregistry.test:8443/library/mysql:latest", "docker.io/library/mysql", "alpine", "localregistry.test:8443/mysql", "localregistry.test:8443/library/mysql"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Events: []WebhookEvent{EventPush},
				Images: []string{"docker.io/library/mysql:latest", "alpine:latest", "localregistry.test:8443/mysql:latest", "localregistry.test:8443/library/mysql:latest", "docker.io/library/mysql", "alpine", "localregistry.test:8443/mysql", "localregistry.test:8443/library/mysql"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Images: []string{"docker.io/library/mysql:latest", "alpine:latest", "localregistry.test:8443/mysql:latest", "localregistry.test:8443/library/mysql:latest", "docker.io/library/mysql", "alpine", "localregistry.test:8443/mysql", "localregistry.test:8443/library/mysql"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"wrong image:no"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"/library/mysql:latest", ":8443/mysql:latest", ":8443/library/mysql:latest", "/library/mysql", ":8443/mysql", ":8443/library/mysql"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"localregistry.test:/mysql:latest", "localregistry.test:/mysql"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"docker.io/library/mysql:", "alpine:", "localregistry.test:8443/mysql:", "localregistry.test:8443/library/mysql:"},
			},
			err: true,
		},
		{
			s: Secret{
				Name:   "secretname",
				Value:  "secretvalue",
				Events: []WebhookEvent{EventPush},
				Images: []string{"alpine:.3"},
			},
			err: true,
		},
	}
	for i, tt := range tests {
		err := tt.s.Validate()
		if tt.err {
			assert.Errorf(t, err, "expected secret validation error on index %d", i)
		} else {
			assert.NoErrorf(t, err, "unexpected secret validation error on index %d", i)
		}
	}
}

func TestAbbreviateValue(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: "***"},
		{name: "very short", value: "abc", want: "***"},
		{name: "short password", value: "hunter2hunter", want: "***"},
		{name: "just below threshold", value: "abcdefghijklmno", want: "***"},
		{name: "threshold", value: "abcdefghijklmnop", want: "ab...op"},
		{name: "medium", value: "abcdefghijklmnopqrstuvwx", want: "abc...vwx"},
		{name: "uuid", value: "12345678-1234-1234-1234-123456789012", want: "1234...9012"},
		{name: "long token", value: "ghp_" + strings.Repeat("x", 60) + "Z9Kq", want: "ghp_...Z9Kq"},
		{name: "multibyte runes", value: "äöüäöüäöüäöüäöüä", want: "äö...üä"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := abbreviateValue(tt.value)
			assert.Equal(t, tt.want, got)

			// Never expose more than a quarter of the value or more than 8 characters.
			shown := len([]rune(strings.Replace(got, "...", "", 1)))
			if got == "***" {
				shown = 0
			}
			assert.LessOrEqual(t, shown, 8)
			assert.LessOrEqual(t, shown*4, len([]rune(tt.value)))
		})
	}
}
