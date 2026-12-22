package update

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
)

const binaryMode = 0o755

// unzipFile extracts the single file called name from the zip archive into dst.
func unzipFile(dst, archivePath, name string) error {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()

	src, err := archive.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()

	out, err := os.OpenFile(filepath.Join(dst, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, binaryMode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		return err
	}

	return out.Close()
}
