package utils

import (
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Bounds of the memory limit, in MB. The upper one is what DelGoMemLimit applies
// as "no limit": it is more than the device has.
const (
	MinGoMemLimit int64 = 50
	MaxGoMemLimit int64 = 1024
)

var GoMemLimitFile = "/etc/kvm/GOMEMLIMIT"

// InitGoMemLimit applies the saved limit. The server starts without one when the
// file cannot be used.
func InitGoMemLimit() {
	if !IsGoMemLimitExist() {
		return
	}

	limit, err := GetGoMemLimit()
	if err != nil {
		return
	}

	debug.SetMemoryLimit(limit * 1024 * 1024)
	log.Debugf("set GOMEMLIMIT to %d MB", limit)
}

func IsGoMemLimitValid(limit int64) bool {
	return limit >= MinGoMemLimit && limit <= MaxGoMemLimit
}

func SetGoMemLimit(limit int64) error {
	if !IsGoMemLimitValid(limit) {
		return fmt.Errorf("memory limit %d MB is not between %d and %d", limit, MinGoMemLimit, MaxGoMemLimit)
	}

	debug.SetMemoryLimit(limit * 1024 * 1024)

	log.Debugf("set GOMEMLIMIT to %d MB", limit)

	data := []byte(fmt.Sprintf("%d", limit))
	err := os.WriteFile(GoMemLimitFile, data, 0o644)
	if err != nil {
		log.Errorf("failed to write GOMEMLIMIT: %s", err)
		return err
	}

	return nil
}

// GetGoMemLimit returns the saved limit as it is applied. Earlier versions saved
// any number, so the file can hold one that is out of bounds.
func GetGoMemLimit() (int64, error) {
	data, err := os.ReadFile(GoMemLimitFile)
	if err != nil {
		log.Errorf("failed to read GOMEMLIMIT: %s", err)
		return 0, err
	}

	content := strings.TrimSpace(string(data))
	limit, err := strconv.ParseInt(content, 10, 64)
	if err != nil {
		log.Errorf("failed to parse GOMEMLIMIT: %s", err)
		return 0, err
	}

	return min(max(limit, MinGoMemLimit), MaxGoMemLimit), nil
}

func DelGoMemLimit() error {
	debug.SetMemoryLimit(MaxGoMemLimit * 1024 * 1024)

	err := os.Remove(GoMemLimitFile)
	if err != nil {
		log.Errorf("failed to delete GOMEMLIMIT: %s", err)
		return err
	}

	return nil
}

func IsGoMemLimitExist() bool {
	_, err := os.Stat(GoMemLimitFile)
	return err == nil
}
