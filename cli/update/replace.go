package update

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// replaceExecutable installs the binary at src over the executable at dst.
//
// The new binary is first copied next to dst, because a rename fails when the
// temporary directory is on another volume.
// Windows refuses to overwrite a running executable but allows renaming it, so
// there the old one moves to "<dst>.old", which the next update replaces.
func replaceExecutable(src, dst, goos string) error {
	staged, err := stageBinary(src, filepath.Dir(dst))
	if err != nil {
		return err
	}
	// After a successful rename the staged file is gone and this does nothing.
	defer os.Remove(staged)

	if goos != osWindows {
		return os.Rename(staged, dst)
	}

	old := dst + ".old"
	if err := os.Rename(dst, old); err != nil {
		return fmt.Errorf("could not move the current executable aside: %w", err)
	}
	if err := os.Rename(staged, dst); err != nil {
		// Put the old executable back, so that a failed update leaves a working CLI.
		return errors.Join(err, os.Rename(old, dst))
	}

	return nil
}

// stageBinary copies src to an executable temporary file in dir and returns its path.
func stageBinary(src, dir string) (_ string, err error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()

	out, err := os.CreateTemp(dir, ".crow-update-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = out.Close()
			_ = os.Remove(out.Name())
		}
	}()

	if _, err = io.Copy(out, in); err != nil {
		return "", err
	}
	if err = out.Close(); err != nil {
		return "", err
	}
	if err = os.Chmod(out.Name(), binaryMode); err != nil {
		return "", err
	}

	return out.Name(), nil
}
