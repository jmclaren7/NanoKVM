package tailscale

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	versionTimeout = 30 * time.Second
	// readyTimeout also covers a device that is still booting.
	readyTimeout = 2 * time.Minute
	readyPause   = 2 * time.Second

	// loggedInMark is a file next to the old programs. It is there if the device
	// was logged in before the update.
	loggedInMark = "logged-in"
)

var errNotInstalled = errors.New("tailscale is not installed")

// daemon is the running Tailscale service.
type daemon interface {
	Enabled() bool
	Restart() error
	Status() (*TsStatus, error)
}

type program struct {
	name string
	path string
}

func (i *installer) programs() []program {
	return []program{{"tailscale", i.tailscalePath}, {"tailscaled", i.tailscaledPath}}
}

// update replaces an installed Tailscale by the pinned release if that is newer,
// and puts the old programs back if the new ones do not work. The login state is
// not touched. Like installIfMissing it goes on without its caller, whose
// connection may run through the very service that is restarted.
//
// The two programs take two renames. Until the new pair is known to work, the
// directory i.previous holds the old one. It appears and disappears in one step,
// so it tells finishInterruptedUpdate that an update has not come to its end.
func (i *installer) update(caller context.Context) error {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	if err := caller.Err(); err != nil {
		return err
	}
	if !i.isInstalled() {
		return errNotInstalled
	}
	if !i.isOutdated() {
		return nil
	}
	i.updating.Store(true)
	defer i.updating.Store(false)

	defer func() {
		_ = os.RemoveAll(i.workspace)
	}()
	if err := i.fetch(); err != nil {
		return err
	}
	for _, p := range i.programs() {
		version, err := i.versionOf(filepath.Join(i.workspace, p.name))
		if err != nil || version != i.release.version {
			return fmt.Errorf("the new %s reports version %q: %w", p.name, version, err)
		}
	}

	// From here on nobody else may start, stop or remove the service.
	i.inUse.Lock()
	defer i.inUse.Unlock()

	// The download takes long enough for somebody to do that before.
	if !i.isInstalled() {
		return errNotInstalled
	}
	if !i.isOutdated() {
		return nil
	}
	return i.replace()
}

func (i *installer) replace() error {
	enabled := i.daemon.Enabled()
	loggedIn := false
	if status, err := i.daemon.Status(); err == nil {
		loggedIn = isLoggedIn(status.BackendState)
	}

	if err := i.keepPrevious(loggedIn); err != nil {
		return fmt.Errorf("keep the installed programs: %w", err)
	}

	err := i.moveIntoPlace()
	if err == nil && enabled {
		err = i.daemon.Restart()
		if err == nil {
			err = i.waitUntilReady(i.release.version, loggedIn)
		}
	}
	if err != nil {
		return errors.Join(err, i.rollBack(enabled))
	}

	i.dropPrevious()
	log.Infof("updated tailscale to %s", i.release.version)
	return nil
}

// finishInterruptedUpdate settles an update that a power loss or a restart of
// this server has cut short.
func (i *installer) finishInterruptedUpdate() {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	// Left by a power loss after the end of an update.
	_ = os.RemoveAll(i.previous + ".new")
	if _, err := os.Stat(i.previous); err != nil {
		return
	}
	i.updating.Store(true)
	defer i.updating.Store(false)
	i.inUse.Lock()
	defer i.inUse.Unlock()

	log.Warn("a tailscale update was interrupted")
	_ = os.RemoveAll(i.workspace)

	enabled := i.daemon.Enabled()
	client, clientErr := i.versionOf(i.tailscalePath)
	server, err := i.versionOf(i.tailscaledPath)
	err = errors.Join(clientErr, err)
	if err == nil && client != server {
		err = fmt.Errorf("tailscale is %s, but tailscaled is %s", client, server)
	}
	if err == nil && enabled {
		_, markErr := os.Stat(filepath.Join(i.previous, loggedInMark))
		err = i.waitUntilReady(server, markErr == nil)
	}
	if err == nil {
		i.dropPrevious()
		return
	}

	log.Errorf("going back to the previous tailscale: %s", err)
	if err := i.rollBack(enabled); err != nil {
		log.Errorf("failed to go back to the previous tailscale: %s", err)
	}
}

func (i *installer) keepPrevious(loggedIn bool) error {
	draft := i.previous + ".new"
	if err := errors.Join(os.RemoveAll(i.previous), os.RemoveAll(draft)); err != nil {
		return err
	}
	if err := os.Mkdir(draft, 0o700); err != nil {
		return err
	}
	for _, p := range i.programs() {
		if err := os.Link(p.path, filepath.Join(draft, p.name)); err != nil {
			return err
		}
	}
	if loggedIn {
		if err := os.WriteFile(filepath.Join(draft, loggedInMark), nil, 0o600); err != nil {
			return err
		}
	}
	if err := syncDirectory(draft); err != nil {
		return err
	}
	return renameAndSync(draft, i.previous)
}

func (i *installer) dropPrevious() {
	draft := i.previous + ".new"
	_ = os.RemoveAll(draft)
	err := renameAndSync(i.previous, draft)
	if err == nil {
		err = os.RemoveAll(draft)
	}
	if err != nil {
		log.Errorf("failed to remove the previous tailscale: %s", err)
	}
}

func (i *installer) moveIntoPlace() error {
	for _, p := range i.programs() {
		if err := renameAndSync(filepath.Join(i.workspace, p.name), p.path); err != nil {
			return err
		}
	}
	return nil
}

// rollBack can be repeated: it keeps the previous programs until both are back
// and the service has been restarted with them.
func (i *installer) rollBack(enabled bool) error {
	for _, p := range i.programs() {
		link := p.path + ".previous"
		_ = os.Remove(link)
		if err := os.Link(filepath.Join(i.previous, p.name), link); err != nil {
			return err
		}
		if err := renameAndSync(link, p.path); err != nil {
			return err
		}
		// rename does nothing if both names are the same file already.
		_ = os.Remove(link)
	}
	if !enabled {
		i.dropPrevious()
		return nil
	}

	if err := i.daemon.Restart(); err != nil {
		return err
	}
	version, err := i.versionOf(i.tailscaledPath)
	if err == nil {
		err = i.waitUntilReady(version, false)
	}
	// Also if the old version does not work either: there is nothing left to try.
	i.dropPrevious()
	return err
}

// waitUntilReady waits for the daemon to answer with the given version and, if
// the device was logged in, to be so again.
func (i *installer) waitUntilReady(version string, loggedIn bool) error {
	deadline := time.Now().Add(i.readyTimeout)
	for {
		state := "no answer"
		if status, err := i.daemon.Status(); err == nil {
			state = status.BackendState
			if running := shortVersion(status.Version); running != version {
				state = "version " + running
			}
		}

		switch state {
		case "Running", "Stopped":
			return nil
		case "NeedsLogin", "NeedsMachineAuth", "InUseOtherUser":
			if !loggedIn {
				return nil
			}
		}
		if time.Now().After(deadline) {
			// This is how a working daemon without a network stays.
			if state == "Starting" {
				return nil
			}
			return fmt.Errorf("tailscale %s is not ready: %s", version, state)
		}
		time.Sleep(i.readyPause)
	}
}

func isLoggedIn(state string) bool {
	return state == "Running" || state == "Stopped" || state == "Starting"
}

// isOutdated reports whether the pinned release is newer than one of the
// installed programs and older than none. An unknown version is left alone.
func (i *installer) isOutdated() bool {
	pinned, ok := parseVersion(i.release.version)
	if !ok {
		return false
	}
	outdated := false
	for _, p := range i.programs() {
		text, err := i.versionOf(p.path)
		if err != nil {
			log.Debugf("failed to get the version of %s: %s", p.path, err)
			return false
		}
		installed, ok := parseVersion(text)
		if !ok {
			return false
		}
		switch slices.Compare(installed, pinned) {
		case 1:
			return false
		case -1:
			outdated = true
		}
	}
	return outdated
}

var versionPattern = regexp.MustCompile(`^(\d{1,9})\.(\d{1,9})\.(\d{1,9})`)

// shortVersion cuts "1.80.2-t62b8bf6a0-g3c35ee987" down to "1.80.2". Anything
// that is not a version stays as it is.
func shortVersion(text string) string {
	if short := versionPattern.FindString(text); short != "" {
		return short
	}
	return text
}

func parseVersion(text string) ([]int, bool) {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return nil, false
	}
	parts := make([]int, 0, 3)
	for _, digits := range match[1:] {
		part, err := strconv.Atoi(digits)
		if err != nil {
			return nil, false
		}
		parts = append(parts, part)
	}
	return parts, true
}

// programVersions asks programs for their version, once for each file. Starting
// one takes about a second on the device.
type programVersions struct {
	mutex sync.Mutex
	known map[string]knownVersion
}

type knownVersion struct {
	file    os.FileInfo
	version string
}

func (v *programVersions) of(path string) (string, error) {
	v.mutex.Lock()
	defer v.mutex.Unlock()

	file, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	known, ok := v.known[path]
	if ok && os.SameFile(file, known.file) && file.Size() == known.file.Size() && file.ModTime().Equal(known.file.ModTime()) {
		return known.version, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(output), "\n")
	version := shortVersion(strings.TrimSpace(line))

	if v.known == nil {
		v.known = make(map[string]knownVersion)
	}
	v.known[path] = knownVersion{file: file, version: version}
	return version, nil
}

func renameAndSync(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(to))
}

// A variable for the tests, which look at the files at each of these points.
var syncDirectory = func(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() {
		_ = directory.Close()
	}()
	return directory.Sync()
}
