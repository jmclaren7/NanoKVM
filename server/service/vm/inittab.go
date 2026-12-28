package vm

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/service/storage/diskfs"
)

// isSwapEntry reports whether a line of the inittab turns on the swap file.
func isSwapEntry(line string) bool {
	// id:runlevels:action:process
	fields := strings.SplitN(strings.TrimSpace(line), ":", 4)
	if len(fields) != 4 || strings.HasPrefix(fields[0], "#") {
		return false
	}

	command := strings.Fields(fields[3])
	return len(command) > 1 &&
		filepath.Base(command[0]) == "swapon" &&
		command[len(command)-1] == SwapFile
}

// withSwapEntry returns the inittab with exactly one swap entry, or with none.
// An entry that is already there is kept as it is, and every other line stays
// untouched.
func withSwapEntry(content string, enabled bool) string {
	found := false
	lines := strings.Split(content, "\n")
	output := make([]string, 0, len(lines))

	for _, line := range lines {
		if isSwapEntry(line) {
			if !enabled || found {
				continue
			}
			found = true
		}
		output = append(output, line)
	}

	result := strings.Join(output, "\n")
	if enabled && !found {
		if result != "" && !strings.HasSuffix(result, "\n") {
			result += "\n"
		}
		result += "si11::sysinit:/sbin/swapon " + SwapFile + "\n"
	}

	return result
}

// updateInittab makes the inittab turn the swap file on at boot, or not. The
// file is replaced in one step, through temp, because the device does not boot
// with a truncated one, and it is left alone when it is already right.
func updateInittab(path string, temp string, enabled bool) error {
	info, err := os.Stat(path)
	if !enabled && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	input, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	content := withSwapEntry(string(input), enabled)
	if content == string(input) {
		return nil
	}

	defer func() {
		_ = os.Remove(temp)
	}()
	if err := writeSynced(temp, content, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		return err
	}

	if err := diskfs.SyncDir(filepath.Dir(path)); err != nil {
		log.Warnf("sync after %s update: %s", path, err)
	}

	log.Debugf("updated %s, swap at boot: %t", path, enabled)
	return nil
}

func writeSynced(path string, content string, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	_, err = file.WriteString(content)
	if err == nil {
		// The mode given above is subject to the umask and ignored for a file
		// that an interrupted update left behind.
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	return err
}
