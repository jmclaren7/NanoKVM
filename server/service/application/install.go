package application

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

var (
	mutex      sync.Mutex
	isUpdating bool
)

func acquireUpdateLock() bool {
	mutex.Lock()
	defer mutex.Unlock()

	if isUpdating {
		return false
	}
	isUpdating = true
	return true
}

func releaseUpdateLock() {
	mutex.Lock()
	defer mutex.Unlock()
	isUpdating = false
}

// packageInstaller replaces the installed application with an extracted
// package. appDir, backupDir and the package share one filesystem.
type packageInstaller struct {
	appDir    string
	backupDir string
	rename    func(from, to string) error
	syncFS    func(path string) error
}

func installPreparedPackage(sourceDir string) error {
	installer := packageInstaller{
		appDir:    AppDir,
		backupDir: BackupDir,
		rename:    os.Rename,
		syncFS:    syncFilesystem,
	}
	return installer.install(sourceDir)
}

// install swaps directories by renaming them, so that a power cut at any point
// leaves a complete application or a complete backup and no application. The
// init script S02kvmapp turns the second case into the first at boot.
func (p packageInstaller) install(sourceDir string) error {
	if err := normalizePackageModes(sourceDir); err != nil {
		return fmt.Errorf("failed to set package file modes: %w", err)
	}
	// The renames can reach the disk before the contents of new files do. Write
	// the package out first, or a power cut could leave it with empty files.
	if err := p.syncFS(sourceDir); err != nil {
		return fmt.Errorf("failed to sync package: %w", err)
	}

	// The previous backup goes next to the package, and is deleted with it.
	previousBackup := filepath.Join(filepath.Dir(sourceDir), "previous-backup")
	if err := p.rename(p.backupDir, previousBackup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to set the previous backup aside: %w", err)
	}

	if err := p.rename(p.appDir, p.backupDir); err != nil {
		p.putBack(previousBackup, p.backupDir)
		return fmt.Errorf("failed to backup app: %w", err)
	}
	if err := p.rename(sourceDir, p.appDir); err != nil {
		if restoreErr := p.rename(p.backupDir, p.appDir); restoreErr != nil {
			log.Errorf("Failed to restore backup after update failure: %v", restoreErr)
			return fmt.Errorf("failed to move update in place, restart the device to restore the previous version: %w", err)
		}
		p.putBack(previousBackup, p.backupDir)
		return fmt.Errorf("failed to move update in place: %w", err)
	}

	// The update is in place. Both outcomes of a power cut are fine from here.
	if err := p.syncFS(p.appDir); err != nil {
		log.Warnf("failed to sync installed update: %v", err)
	}
	return nil
}

func (p packageInstaller) putBack(from, to string) {
	if err := p.rename(from, to); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warnf("failed to put %s back: %v", to, err)
	}
}

func syncFilesystem(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return unix.Syncfs(int(dir.Fd()))
}

// normalizePackageModes keeps the file modes the package came with, without
// write access for others. Programs are made executable whatever the package
// says: older updaters did that to every file, so a package with wrong modes
// went unnoticed.
func normalizePackageModes(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		program, err := isProgram(path)
		if err != nil {
			return err
		}
		mode := info.Mode().Perm()&^0o022 | 0o400
		if program {
			mode |= 0o755
		}
		if mode == info.Mode().Perm() {
			return nil
		}
		return os.Chmod(path, mode)
	})
}

// isProgram reports whether a file is a script or an ELF program. Libraries and
// kernel modules are ELF files too, but are never executed themselves.
func isProgram(path string) (bool, error) {
	name := filepath.Base(path)
	if strings.HasSuffix(name, ".ko") || strings.HasSuffix(name, ".so") || strings.Contains(name, ".so.") {
		return false, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	magic := make([]byte, 4)
	n, err := io.ReadFull(file, magic)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	magic = magic[:n]
	return bytes.HasPrefix(magic, []byte("#!")) || bytes.Equal(magic, []byte("\x7fELF")), nil
}
