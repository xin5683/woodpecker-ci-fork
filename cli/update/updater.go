package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/rs/zerolog/log"

	"codefloe.com/crowci/crow/v7/version"
)

func CheckForUpdate(ctx context.Context, force bool) (*NewVersion, error) {
	return checkForUpdate(ctx, crowVersionURL, force)
}

func checkForUpdate(ctx context.Context, versionURL string, force bool) (*NewVersion, error) {
	log.Debug().Msgf("current version: %s", version.String())

	// Skip update check for development builds (dev, dev-<hash>, next-<version>)
	if !force && isDevVersion(version.String()) {
		log.Debug().Msgf("skipping update check for development version")
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, versionURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("failed to fetch the latest release")
	}

	var versionEntries []VersionEntry
	if err := json.NewDecoder(resp.Body).Decode(&versionEntries); err != nil {
		return nil, err
	}

	var upstreamVersion string
	for _, entry := range versionEntries {
		for _, alias := range entry.Aliases {
			if alias == "latest" {
				upstreamVersion = entry.Version
				break
			}
		}
		if upstreamVersion != "" {
			break
		}
	}

	if upstreamVersion == "" {
		return nil, errors.New("could not find latest version in version list")
	}

	installedVersion := normalizeVersion(strings.TrimPrefix(version.Version, "v"))
	upstreamVersion = normalizeVersion(strings.TrimPrefix(upstreamVersion, "v"))

	// using the latest release
	if installedVersion == upstreamVersion && !force {
		log.Debug().Msgf("no new version available")
		return nil, nil
	}

	log.Debug().Msgf("new version available: %s", upstreamVersion)

	return &NewVersion{
		Version:  upstreamVersion,
		AssetURL: assetURL(upstreamVersion, runtime.GOOS, runtime.GOARCH),
	}, nil
}

// assetURL returns the release archive for a platform. Windows builds ship as zip, all others as tar.gz.
func assetURL(version, goos, goarch string) string {
	ext := extTarGz
	if goos == osWindows {
		ext = extZip
	}
	return fmt.Sprintf(BinaryURL, version, goos, goarch, ext)
}

func downloadNewVersion(ctx context.Context, downloadURL string) (string, error) {
	log.Debug().Msgf("downloading new version from %s ...", downloadURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errors.New("failed to download the new version")
	}

	ext := extTarGz
	if strings.HasSuffix(downloadURL, extZip) {
		ext = extZip
	}
	file, err := os.CreateTemp("", "crow-cli-*"+ext)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if _, err := io.Copy(file, resp.Body); err != nil {
		return "", err
	}

	log.Debug().Msgf("new version downloaded to %s", file.Name())

	return file.Name(), nil
}

// extractNewVersion unpacks the archive, removes it and returns the path of the extracted binary.
func extractNewVersion(archivePath string) (string, error) {
	log.Debug().Msgf("extracting new version from %s ...", archivePath)

	tmpDir, err := os.MkdirTemp("", "crow-cli-*")
	if err != nil {
		return "", err
	}

	binary := "crow"
	if strings.HasSuffix(archivePath, extZip) {
		binary = "crow.exe"
		err = unzipFile(tmpDir, archivePath, binary)
	} else {
		err = unTarFile(tmpDir, archivePath)
	}
	if err != nil {
		return "", err
	}

	if err := os.Remove(archivePath); err != nil {
		return "", err
	}

	log.Debug().Msgf("new version extracted to %s", tmpDir)

	return filepath.Join(tmpDir, binary), nil
}

func unTarFile(dst, archivePath string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()

	return UnTar(dst, file)
}

// isDevVersion returns true if the version string indicates a development build
// rather than a proper semver release (e.g., "dev", "dev-abc123", "next-2.0").
func isDevVersion(v string) bool {
	return v == "dev" ||
		strings.HasPrefix(v, "dev-") ||
		strings.HasPrefix(v, "next-")
}

// normalizeVersion ensures version strings are comparable by padding to 3 parts (e.g., "4.5" becomes "4.5.0").
func normalizeVersion(v string) string {
	parts := strings.Split(v, ".")
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	return strings.Join(parts[:3], ".")
}
