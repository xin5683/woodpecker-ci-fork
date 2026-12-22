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

package pluginregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/distribution/reference"
)

// IndexVersion is the only index format version this build understands.
const IndexVersion = 1

// maxIndexSize caps how much of an index is read.
const maxIndexSize = 32 << 20

// defaultFetchTimeout bounds a fetch when the caller passes no client.
const defaultFetchTimeout = 30 * time.Second

// Index is the generated plugin registry index, `index.json`.
type Index struct {
	Version int      `json:"version"`
	Plugins []*Entry `json:"plugins"`

	// Problems lists entries and manifests that were dropped because they are
	// invalid or duplicate.
	Problems []string `json:"-"`

	byImage map[string]*Entry
}

// Entry is one plugin of the index.
type Entry struct {
	Name       string    `json:"name"`
	Image      string    `json:"image"`
	Source     string    `json:"source,omitempty"`
	Categories []string  `json:"categories,omitempty"`
	Official   bool      `json:"official,omitempty"`
	Manifest   *Manifest `json:"manifest,omitempty"`
}

type rawEntry struct {
	Entry
	Manifest json.RawMessage `json:"manifest,omitempty"`
}

// ParseIndex reads an index. Manifests are read leniently: fields this Crow
// does not know are ignored. A plugin whose manifest is still invalid stays
// listed without it, and an entry with an invalid or duplicate image is
// dropped; each reason is added to Problems.
func ParseIndex(data []byte) (*Index, error) {
	var raw struct {
		Version int         `json:"version"`
		Plugins []*rawEntry `json:"plugins"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse plugin index: %w", err)
	}
	if raw.Version != IndexVersion {
		return nil, fmt.Errorf("unsupported plugin index version %d, this Crow supports version %d", raw.Version, IndexVersion)
	}

	idx := &Index{Version: raw.Version, byImage: map[string]*Entry{}}
	for _, r := range raw.Plugins {
		if r == nil || r.Image == "" {
			continue
		}
		entry := r.Entry
		if len(r.Manifest) > 0 && string(r.Manifest) != "null" {
			m, err := parseManifestLenient(r.Manifest)
			if err != nil {
				idx.Problems = append(idx.Problems, fmt.Sprintf("%s: %v", r.Image, err))
			} else {
				entry.Manifest = m
			}
		}
		key := imageKey(entry.Image)
		if key == "" {
			idx.Problems = append(idx.Problems, fmt.Sprintf("%s: not a valid image name", entry.Image))
			continue
		}
		if other, ok := idx.byImage[key]; ok {
			idx.Problems = append(idx.Problems, fmt.Sprintf("%s: listed twice, as `%s` and `%s`; the first entry is used", entry.Image, other.Name, entry.Name))
			continue
		}
		idx.Plugins = append(idx.Plugins, &entry)
		idx.byImage[key] = &entry
	}
	return idx, nil
}

// Lookup returns the entry of an image, ignoring its tag and digest.
func (idx *Index) Lookup(image string) *Entry {
	if idx == nil {
		return nil
	}
	return idx.byImage[imageKey(image)]
}

// Manifest returns the manifest of an image, or nil when the index has none.
func (idx *Index) Manifest(image string) *Manifest {
	if e := idx.Lookup(image); e != nil {
		return e.Manifest
	}
	return nil
}

// imageKey returns the fully qualified repository of an image without tag
// or digest, so `alpine:3` and `docker.io/library/alpine` match.
func imageKey(image string) string {
	named, err := reference.ParseNormalizedNamed(strings.TrimSpace(image))
	if err != nil {
		return ""
	}
	return reference.TrimNamed(named).Name()
}

// IsURL reports whether an index source is fetched over HTTP instead of read
// from a file.
func IsURL(source string) bool {
	return strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://")
}

// LoadIndex reads an index from an http(s) URL or a local file.
func LoadIndex(ctx context.Context, client *http.Client, source string) (*Index, error) {
	var data []byte
	var err error
	if IsURL(source) {
		data, err = fetch(ctx, client, source)
	} else {
		data, err = os.ReadFile(source)
	}
	if err != nil {
		return nil, fmt.Errorf("load plugin index from %s: %w", source, err)
	}
	return ParseIndex(data)
}

func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: defaultFetchTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxIndexSize {
		return nil, errors.New("index is larger than 32 MiB")
	}
	return data, nil
}
