package utils

import (
	"errors"
	"os"
)

// RestrictToOwner takes a file away from everyone but its owner. A missing file
// is not an error. Anything that is not a regular file is left alone, because a
// configured path can also name a device such as /dev/null.
func RestrictToOwner(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	mode := info.Mode()
	if !mode.IsRegular() || mode.Perm()&0o077 == 0 {
		return nil
	}
	return os.Chmod(path, mode.Perm()&0o700)
}
