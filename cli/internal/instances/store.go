// Copyright 2026 Crow CI Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package instances manages the Crow servers the CLI knows about: the
// instances file, stored tokens, and picking the server for a command.
package instances

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	crowmcp "codefloe.com/crowci/crow/v7/crow-go/mcp"
)

const (
	// FileName is the instances file, shared by the CLI and `crow mcp`.
	FileName = "instances.yaml"
	// LegacyFileName is the file `crow mcp` used before instances.yaml.
	LegacyFileName = "mcp.yaml"
	// CredentialsFileName holds tokens stored with `crow server login`.
	CredentialsFileName = "credentials.yaml"

	dirPerm         = 0o700
	filePerm        = 0o600
	credentialsPerm = 0o600
)

// DefaultPath returns $XDG_CONFIG_HOME/crow/instances.yaml (or the platform
// equivalent), or "" if no config directory is known.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "crow", FileName)
}

// storedToken binds a token to the URL it was stored for, so editing the
// URL of a server never sends the token to another host.
type storedToken struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

type credentials struct {
	Tokens map[string]storedToken `yaml:"tokens"`
}

// Store is the instances file plus the tokens stored next to it.
type Store struct {
	// Path is where Save writes the instances file.
	Path string
	// ReadFrom is the file the instances were read from; it differs from
	// Path when the legacy mcp.yaml was read. Empty if no file existed.
	ReadFrom  string
	Instances []crowmcp.Instance

	tokens map[string]storedToken
	// written is the instances file as Save would write it for the state
	// read from disk; Save skips rewriting an unchanged file, which keeps
	// hand-written comments and layout.
	written []byte
	// migrated is set once Save wrote instances.yaml in place of mcp.yaml.
	migrated bool
}

// Open reads the instances file at path, or at DefaultPath if path is empty.
// If the default instances.yaml does not exist, mcp.yaml next to it is read
// instead; Save then writes instances.yaml. A missing file yields an empty
// store.
func Open(path string) (*Store, error) {
	isDefault := path == ""
	if isDefault {
		path = DefaultPath()
		if path == "" {
			return nil, errors.New("cannot determine the user config directory; pass --config")
		}
	}
	s := &Store{Path: path, tokens: map[string]storedToken{}}

	candidates := []string{path}
	if isDefault {
		candidates = append(candidates, filepath.Join(filepath.Dir(path), LegacyFileName))
	}
	for _, p := range candidates {
		buf, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		if err := checkTopLevelKeys(buf, "instances"); err != nil {
			return nil, fmt.Errorf("%s is not an instances file (%w); pass another --config", p, err)
		}
		cfg, err := crowmcp.ParseConfig(buf)
		if err != nil {
			return nil, fmt.Errorf("invalid instances file %s: %w", p, err)
		}
		s.ReadFrom = p
		s.Instances = cfg.Instances
		if s.written, err = marshalInstances(s.Instances); err != nil {
			return nil, err
		}
		break
	}

	buf, err := os.ReadFile(s.credentialsPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", s.credentialsPath(), err)
	default:
		if err := checkTopLevelKeys(buf, "tokens"); err != nil {
			return nil, fmt.Errorf("%s is not a crow credentials file (%w); pass another --config", s.credentialsPath(), err)
		}
		var creds credentials
		if err := yaml.Unmarshal(buf, &creds); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.credentialsPath(), err)
		}
		for name, tok := range creds.Tokens {
			s.tokens[name] = tok
		}
	}
	return s, nil
}

// checkTopLevelKeys rejects files with top-level keys other than allowed,
// such as an old Woodpecker CLI config or another tool's credentials, so
// Save never overwrites an unrelated file.
func checkTopLevelKeys(buf []byte, allowed string) error {
	var top map[string]any
	if err := yaml.Unmarshal(buf, &top); err != nil {
		return err
	}
	for k := range top {
		if k != allowed {
			return fmt.Errorf("unexpected key %q", k)
		}
	}
	return nil
}

func (s *Store) credentialsPath() string {
	return filepath.Join(filepath.Dir(s.Path), CredentialsFileName)
}

// Save writes the instances file and the credentials file. Tokens of
// instances that no longer exist are dropped.
func (s *Store) Save() error {
	if err := (&crowmcp.Config{Instances: s.Instances}).ValidateStructure(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), dirPerm); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	s.migrated = false
	buf, err := marshalInstances(s.Instances)
	if err != nil {
		return err
	}
	if s.ReadFrom != s.Path || !bytes.Equal(buf, s.written) {
		if err := writeFile(s.Path, buf, filePerm); err != nil {
			return err
		}
		s.migrated = s.ReadFrom != "" && s.ReadFrom != s.Path
		s.ReadFrom, s.written = s.Path, buf
	}

	for name, st := range s.tokens {
		if inst, ok := s.Get(name); !ok || normalizeURL(inst.URL) != normalizeURL(st.URL) {
			delete(s.tokens, name)
		}
	}
	if len(s.tokens) == 0 {
		if err := os.Remove(s.credentialsPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	buf, err = yaml.Marshal(credentials{Tokens: s.tokens})
	if err != nil {
		return err
	}
	return writeFile(s.credentialsPath(), buf, credentialsPerm)
}

// Migrated reports whether the last Save wrote instances.yaml in place of
// the legacy mcp.yaml, which is left untouched and no longer read.
func (s *Store) Migrated() bool {
	return s.migrated
}

func marshalInstances(insts []crowmcp.Instance) ([]byte, error) {
	return yaml.Marshal(crowmcp.Config{Instances: insts})
}

// writeFile replaces path atomically so a crash never leaves a truncated
// file. A symlink is followed, so a file linked from a dotfiles repository
// stays linked.
func writeFile(path string, buf []byte, perm os.FileMode) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(buf); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Names returns the configured instance names.
func (s *Store) Names() []string {
	names := make([]string, 0, len(s.Instances))
	for _, inst := range s.Instances {
		names = append(names, inst.Name)
	}
	return names
}

// Get returns the named instance.
func (s *Store) Get(name string) (crowmcp.Instance, bool) {
	i := s.index(name)
	if i < 0 {
		return crowmcp.Instance{}, false
	}
	return s.Instances[i], true
}

func (s *Store) index(name string) int {
	return slices.IndexFunc(s.Instances, func(inst crowmcp.Instance) bool { return inst.Name == name })
}

// Add appends an instance. The first instance becomes the default.
func (s *Store) Add(inst crowmcp.Instance) error {
	if inst.Name == "" {
		return errors.New("name must not be empty")
	}
	if strings.Contains(inst.Name, "://") || strings.ContainsAny(inst.Name, " \t/") {
		return fmt.Errorf("invalid name %q: use letters, digits, dots, dashes or underscores", inst.Name)
	}
	if _, ok := s.Get(inst.Name); ok {
		return fmt.Errorf("server %q already exists", inst.Name)
	}
	u, err := url.Parse(inst.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("server url %q must start with http:// or https://", inst.URL)
	}
	inst.URL = strings.TrimRight(inst.URL, "/")
	if existing, ok := s.ByURL(inst.URL); ok {
		return fmt.Errorf("%s is already configured as %q", inst.URL, existing.Name)
	}
	if len(s.Instances) == 0 {
		inst.Default = true
	}
	if inst.Default {
		s.clearDefault()
	}
	s.Instances = append(s.Instances, inst)
	return nil
}

// Update replaces the named instance.
func (s *Store) Update(inst crowmcp.Instance) error {
	i := s.index(inst.Name)
	if i < 0 {
		return unknownError(inst.Name, s.Names())
	}
	s.Instances[i] = inst
	return nil
}

// Remove deletes the named instance and its stored token. If exactly one
// instance remains, it becomes the default.
func (s *Store) Remove(name string) error {
	i := s.index(name)
	if i < 0 {
		return unknownError(name, s.Names())
	}
	s.Instances = slices.Delete(s.Instances, i, i+1)
	delete(s.tokens, name)
	if len(s.Instances) == 1 {
		s.Instances[0].Default = true
	}
	return nil
}

// SetDefault marks the named instance as the default.
func (s *Store) SetDefault(name string) error {
	i := s.index(name)
	if i < 0 {
		return unknownError(name, s.Names())
	}
	s.clearDefault()
	s.Instances[i].Default = true
	return nil
}

func (s *Store) clearDefault() {
	for i := range s.Instances {
		s.Instances[i].Default = false
	}
}

// Default returns the instance marked as default.
func (s *Store) Default() (crowmcp.Instance, bool) {
	for _, inst := range s.Instances {
		if inst.Default {
			return inst, true
		}
	}
	return crowmcp.Instance{}, false
}

// ByURL returns the instance with the given URL, ignoring a trailing slash
// and the case of scheme and host.
func (s *Store) ByURL(raw string) (crowmcp.Instance, bool) {
	want := normalizeURL(raw)
	for _, inst := range s.Instances {
		if normalizeURL(inst.URL) == want {
			return inst, true
		}
	}
	return crowmcp.Instance{}, false
}

func normalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

// storedFor returns the token stored for inst, if it was stored for inst's URL.
func (s *Store) storedFor(inst crowmcp.Instance) string {
	st, ok := s.tokens[inst.Name]
	if !ok || normalizeURL(st.URL) != normalizeURL(inst.URL) {
		return ""
	}
	return st.Token
}

// HasStoredToken reports whether a token is stored for the named instance
// and its current URL.
func (s *Store) HasStoredToken(name string) bool {
	inst, ok := s.Get(name)
	return ok && s.storedFor(inst) != ""
}

// SetToken stores a token for the named instance and its current URL.
func (s *Store) SetToken(name, token string) {
	inst, ok := s.Get(name)
	if !ok {
		return
	}
	s.tokens[name] = storedToken{URL: inst.URL, Token: token}
}

// DeleteToken forgets the stored token of the named instance.
func (s *Store) DeleteToken(name string) bool {
	_, ok := s.tokens[name]
	delete(s.tokens, name)
	return ok
}

// Resolved returns the instance with its stored token attached, unless it
// gets its token from token_env or token_command.
func (s *Store) Resolved(inst crowmcp.Instance) crowmcp.Instance {
	if tok := s.storedFor(inst); tok != "" && !inst.HasExternalTokenSource() {
		return inst.WithToken(tok)
	}
	return inst
}

// Config returns every instance with its stored token attached.
func (s *Store) Config() *crowmcp.Config {
	out := make([]crowmcp.Instance, 0, len(s.Instances))
	for _, inst := range s.Instances {
		out = append(out, s.Resolved(inst))
	}
	return &crowmcp.Config{Instances: out}
}

func unknownError(name string, names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("unknown server %q: no servers configured, add one with `crow server add <name> <url>`", name)
	}
	return fmt.Errorf("unknown server %q, configured servers: %s", name, strings.Join(names, ", "))
}
