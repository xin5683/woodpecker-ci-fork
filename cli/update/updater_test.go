package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codefloe.com/crowci/crow/v7/version"
)

func TestCheckForUpdate(t *testing.T) {
	version.Version = "1.0.0"
	fixtureHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/versions.json" {
			http.NotFound(w, r)
			return
		}

		// Return a JSON array of VersionEntry objects
		_, _ = io.WriteString(w, `[
			{"version": "1.0.1", "title": "Release 1.0.1", "aliases": ["latest"]},
			{"version": "1.0.2", "title": "Release 1.0.2", "aliases": ["dev"]},
			{"version": "1.0.3", "title": "Release 1.0.3", "aliases": ["rc"]}
		]`)
	}
	ts := httptest.NewServer(http.HandlerFunc(fixtureHandler))
	defer ts.Close()

	newVersion, err := checkForUpdate(t.Context(), ts.URL+"/versions.json", false)
	if err != nil {
		t.Fatalf("Failed to check for updates: %v", err)
	}

	if newVersion == nil || newVersion.Version != "1.0.1" {
		t.Fatalf("Expected a new version 1.0.1, got: %s", newVersion)
	}
}

func TestDownloadNewVersion(t *testing.T) {
	downloadFilePath := "/crow-cli_linux_amd64.tar.gz"

	fixtureHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != downloadFilePath {
			http.NotFound(w, r)
			return
		}

		_, _ = io.WriteString(w, `blob`)
	}
	ts := httptest.NewServer(http.HandlerFunc(fixtureHandler))
	defer ts.Close()

	file, err := downloadNewVersion(t.Context(), ts.URL+downloadFilePath)
	if err != nil {
		t.Fatalf("Failed to download new version: %v", err)
	}

	if file == "" {
		t.Fatalf("Expected a file path, got: %s", file)
	}

	_ = os.Remove(file)
}

func TestAssetURL(t *testing.T) {
	const base = "https://codefloe.com/crowci/crow/releases/download/v7.5.0/"

	tests := []struct {
		goos, goarch, want string
	}{
		{"linux", "amd64", base + "crow-cli_linux_amd64.tar.gz"},
		{"darwin", "arm64", base + "crow-cli_darwin_arm64.tar.gz"},
		{"windows", "amd64", base + "crow-cli_windows_amd64.zip"},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			assert.Equal(t, tt.want, assetURL("7.5.0", tt.goos, tt.goarch))
		})
	}
}

func writeArchive(t *testing.T, w io.Writer, ext, name, content string) {
	t.Helper()

	if ext == extZip {
		zw := zip.NewWriter(w)
		f, err := zw.Create(name)
		require.NoError(t, err)
		_, err = io.WriteString(f, content)
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		return
	}

	gw := gzip.NewWriter(w)
	tw := tar.NewWriter(gw)
	require.NoError(t, tw.WriteHeader(&tar.Header{
		Name: name, Typeflag: tar.TypeReg, Mode: binaryMode, Size: int64(len(content)),
	}))
	_, err := io.WriteString(tw, content)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())
}

func TestDownloadAndExtract(t *testing.T) {
	for ext, binary := range map[string]string{extTarGz: "crow", extZip: "crow.exe"} {
		t.Run(ext, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeArchive(t, w, ext, binary, "new")
			}))
			defer ts.Close()

			archive, err := downloadNewVersion(t.Context(), ts.URL+"/crow-cli"+ext)
			require.NoError(t, err)

			binFile, err := extractNewVersion(archive)
			require.NoError(t, err)
			assert.Equal(t, binary, filepath.Base(binFile))
			assert.NoFileExists(t, archive)

			content, err := os.ReadFile(binFile)
			require.NoError(t, err)
			assert.Equal(t, "new", string(content))
		})
	}
}

func TestExtractZipWithoutBinary(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	archive := filepath.Join(t.TempDir(), "crow-cli.zip")
	f, err := os.Create(archive)
	require.NoError(t, err)
	writeArchive(t, f, extZip, "README.md", "text")
	require.NoError(t, f.Close())

	_, err = extractNewVersion(archive)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestReplaceExecutable(t *testing.T) {
	tests := []struct {
		goos string
		want map[string]string
	}{
		{"linux", map[string]string{"crow": "new", "crow.old": "older"}},
		{osWindows, map[string]string{"crow": "new", "crow.old": "current"}},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "crow")
			require.NoError(t, os.WriteFile(src, []byte("new"), 0o600))
			dir := t.TempDir()
			dst := filepath.Join(dir, "crow")
			require.NoError(t, os.WriteFile(dst, []byte("current"), 0o600))
			require.NoError(t, os.WriteFile(dst+".old", []byte("older"), 0o600))

			require.NoError(t, replaceExecutable(src, dst, tt.goos))

			got := map[string]string{}
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			for _, e := range entries {
				content, err := os.ReadFile(filepath.Join(dir, e.Name()))
				require.NoError(t, err)
				got[e.Name()] = string(content)
			}
			assert.Equal(t, tt.want, got)

			info, err := os.Stat(dst)
			require.NoError(t, err)
			assert.NotZero(t, info.Mode()&0o100)
		})
	}
}
