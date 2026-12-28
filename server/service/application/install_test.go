package application

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	bootCheckScript    = "../../../kvmapp/system/init.d/S02kvmapp"
	installInitScripts = "../../../kvmapp/system/install-init-scripts.sh"
)

// absolutePath matches an absolute path at the start of a word in a script.
var absolutePath = regexp.MustCompile(`(?:^|[\s"'=])(/[a-z][^\s"';]*)`)

// fakeDevice is a temporary root filesystem with an installed application.
type fakeDevice struct {
	root      string
	app       string
	backup    string
	workspace string
	source    string
}

// appFiles lists an application the way older updaters walked it: in lexical
// order, which puts "version" last.
func appFiles(version string) map[string]string {
	return map[string]string{
		"kvm/fps":                    "30\n",
		"kvm_system/kvm_system":      "\x7fELF system " + version,
		"server/NanoKVM-Server":      "\x7fELF server " + version,
		"server/dl_lib/libkvm.so":    "\x7fELF library " + version,
		"server/web/index.html":      "<html>" + version,
		"system/firmware/boot.sd":    "firmware " + version,
		"system/init.d/S95nanokvm":   "#!/bin/sh\n# " + version + "\n",
		"system/firmware/mipi_rx.ko": "\x7fELF module " + version,
		"version":                    version + "\n",
	}
}

func writeApp(t *testing.T, dir string, version string) {
	t.Helper()
	for name, data := range appFiles(version) {
		writeFile(t, filepath.Join(dir, name), data, 0o644)
	}
}

func writeFile(t *testing.T, path string, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func newFakeDevice(t *testing.T, oldVersion, newVersion string) fakeDevice {
	t.Helper()
	root := t.TempDir()
	device := fakeDevice{
		root:      root,
		app:       filepath.Join(root, "kvmapp"),
		backup:    filepath.Join(root, "root/old"),
		workspace: filepath.Join(root, "root/.kvmcache", updateWorkspacePrefix+"1"),
	}
	device.source = filepath.Join(device.workspace, "nanokvm_"+newVersion)
	writeApp(t, device.app, oldVersion)
	writeApp(t, device.source, newVersion)
	writeFile(t, filepath.Join(device.source, "kvm_new_app"), "", 0o644)
	return device
}

func (d fakeDevice) installer() packageInstaller {
	return packageInstaller{
		appDir:    d.app,
		backupDir: d.backup,
		rename:    os.Rename,
		syncFS:    syncFilesystem,
	}
}

// deviceScript returns a copy of a shell script with its absolute paths moved
// below the fake root. It refuses a script that would still reach a real one.
func (d fakeDevice) deviceScript(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	for _, dir := range []string{"/kvmapp", "/root/old", "/root/.kvmcache", "/etc/init.d"} {
		script = strings.ReplaceAll(script, "="+dir, "="+filepath.Join(d.root, dir))
	}
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, match := range absolutePath.FindAllStringSubmatch(line, -1) {
			if !strings.HasPrefix(match[1], d.root) {
				t.Fatalf("%s uses %s outside the fake root", path, match[1])
			}
		}
	}
	copied := filepath.Join(t.TempDir(), filepath.Base(path))
	writeFile(t, copied, script, 0o755)
	return copied
}

func (d fakeDevice) boot(t *testing.T) string {
	t.Helper()
	// The exit status only shows on the console: init goes on either way.
	output, _ := exec.Command("sh", d.deviceScript(t, bootCheckScript), "start").CombinedOutput()
	return string(output)
}

// treeVersion returns the version of a complete application, and fails the test
// when files are missing or belong to different versions.
func treeVersion(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "version"))
	if err != nil {
		t.Fatalf("no application in %s: %v", dir, err)
	}
	version := strings.TrimSpace(string(data))
	for name, want := range appFiles(version) {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s is not a complete %s: %s = %q, %v", dir, version, name, got, err)
		}
	}
	return version
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestInstallReplacesTheApplicationAndKeepsABackup(t *testing.T) {
	device := newFakeDevice(t, "1.0.0", "2.0.0")
	writeApp(t, device.backup, "0.9.0")

	if err := device.installer().install(device.source); err != nil {
		t.Fatal(err)
	}
	if got := treeVersion(t, device.app); got != "2.0.0" {
		t.Fatalf("installed version = %s", got)
	}
	if got := treeVersion(t, device.backup); got != "1.0.0" {
		t.Fatalf("backup version = %s", got)
	}

	device.boot(t)
	if got := treeVersion(t, device.app); got != "2.0.0" {
		t.Fatalf("a normal boot changed the version to %s", got)
	}
	if !exists(device.backup) {
		t.Fatal("a normal boot used up the backup")
	}
}

func TestInstallSyncsThePackageBeforeTouchingTheApplication(t *testing.T) {
	device := newFakeDevice(t, "1.0.0", "2.0.0")
	var steps []string
	installer := device.installer()
	installer.rename = func(from, to string) error {
		steps = append(steps, "rename")
		return os.Rename(from, to)
	}
	installer.syncFS = func(path string) error {
		steps = append(steps, "sync")
		return nil
	}
	if err := installer.install(device.source); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(steps, " "); got != "sync rename rename rename sync" {
		t.Fatalf("steps = %s", got)
	}

	device = newFakeDevice(t, "1.0.0", "2.0.0")
	installer = device.installer()
	installer.syncFS = func(string) error { return errors.New("I/O error") }
	if err := installer.install(device.source); err == nil {
		t.Fatal("a package that did not reach the disk was installed")
	}
	if got := treeVersion(t, device.app); got != "1.0.0" {
		t.Fatalf("version after a failed sync = %s", got)
	}
}

type powerCut struct{}

// TestPowerCutDuringInstall stops the installer before and after every rename
// and boots the device. A panic leaves no chance to clean up, like a power cut.
func TestPowerCutDuringInstall(t *testing.T) {
	const renames = 3 // backup aside, application to backup, package in place
	for _, withBackup := range []bool{false, true} {
		for done := 0; done <= renames; done++ {
			t.Run(fmt.Sprintf("backup=%v/renames=%d", withBackup, done), func(t *testing.T) {
				device := newFakeDevice(t, "1.0.0", "2.0.0")
				if withBackup {
					writeApp(t, device.backup, "0.9.0")
				}

				count := 0
				installer := device.installer()
				installer.rename = func(from, to string) error {
					if count == done {
						panic(powerCut{})
					}
					count++
					return os.Rename(from, to)
				}
				installer.syncFS = func(string) error {
					if count == renames {
						panic(powerCut{})
					}
					return nil
				}
				func() {
					defer func() {
						if cause := recover(); cause != nil {
							if _, ok := cause.(powerCut); !ok {
								panic(cause)
							}
						}
					}()
					_ = installer.install(device.source)
					t.Fatal("the installer was not interrupted")
				}()

				output := device.boot(t)
				want := "1.0.0"
				if done == renames {
					want = "2.0.0"
				}
				if got := treeVersion(t, device.app); got != want {
					t.Fatalf("version after boot = %s, want %s (%s)", got, want, output)
				}

				// A second boot must not change anything.
				device.boot(t)
				if got := treeVersion(t, device.app); got != want {
					t.Fatalf("version after second boot = %s, want %s", got, want)
				}
			})
		}
	}
}

// TestFailedRenameDuringInstall fails one rename at a time and lets the
// installer recover without a reboot.
func TestFailedRenameDuringInstall(t *testing.T) {
	for failing := 1; failing <= 3; failing++ {
		t.Run(fmt.Sprintf("rename=%d", failing), func(t *testing.T) {
			device := newFakeDevice(t, "1.0.0", "2.0.0")
			writeApp(t, device.backup, "0.9.0")

			count := 0
			installer := device.installer()
			installer.rename = func(from, to string) error {
				if count++; count == failing {
					return errors.New("injected failure")
				}
				return os.Rename(from, to)
			}
			if err := installer.install(device.source); err == nil {
				t.Fatal("the failure was not reported")
			}
			if got := treeVersion(t, device.app); got != "1.0.0" {
				t.Fatalf("version after a failed install = %s", got)
			}
			if got := treeVersion(t, device.backup); got != "0.9.0" {
				t.Fatalf("backup after a failed install = %s", got)
			}
		})
	}
}

func TestFailedInstallAndFailedRestoreIsRepairedAtBoot(t *testing.T) {
	device := newFakeDevice(t, "1.0.0", "2.0.0")
	installer := device.installer()
	installer.rename = func(from, to string) error {
		if to == device.app {
			return errors.New("injected failure")
		}
		return os.Rename(from, to)
	}
	err := installer.install(device.source)
	if err == nil || !strings.Contains(err.Error(), "restart the device") {
		t.Fatalf("error = %v, want one that says how to recover", err)
	}
	// The handlers delete the workspace when an install fails.
	if err := os.RemoveAll(device.workspace); err != nil {
		t.Fatal(err)
	}
	device.boot(t)
	if got := treeVersion(t, device.app); got != "1.0.0" {
		t.Fatalf("version after boot = %s", got)
	}
}

// TestPowerCutDuringOlderUpdater covers a device that went back to a version
// whose updater moves one file at a time. The boot check stays installed there.
func TestPowerCutDuringOlderUpdater(t *testing.T) {
	names := []string{"kvm_new_app"}
	for name := range appFiles("2.0.0") {
		names = append(names, name)
	}
	sort.Strings(names)

	for moved := 0; moved <= len(names); moved++ {
		t.Run(fmt.Sprintf("files=%d", moved), func(t *testing.T) {
			device := newFakeDevice(t, "1.0.0", "2.0.0")
			if err := os.Rename(device.app, device.backup); err != nil {
				t.Fatal(err)
			}
			// It left the directories of the previous version in place.
			for _, dir := range []string{"kvm", "kvm_system", "server/web", "system/init.d"} {
				if err := os.MkdirAll(filepath.Join(device.app, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range names[:moved] {
				data, err := os.ReadFile(filepath.Join(device.source, name))
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(device.app, name), string(data), 0o755)
			}

			output := device.boot(t)
			want := "1.0.0"
			if moved == len(names) {
				want = "2.0.0"
			}
			if got := treeVersion(t, device.app); got != want {
				t.Fatalf("version after boot = %s, want %s (%s)", got, want, output)
			}
		})
	}
}

func TestPowerCutDuringBootCheck(t *testing.T) {
	mv, err := exec.LookPath("mv")
	if err != nil {
		t.Skip("mv not found")
	}
	device := newFakeDevice(t, "1.0.0", "2.0.0")
	if err := os.Rename(device.app, device.backup); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(device.app, "kvm_new_app"), "", 0o755)

	// Kill the script right after its first rename.
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "mv"), "#!/bin/sh\n"+mv+" \"$@\"\nkill -9 $PPID\n", 0o755)
	cmd := exec.Command("sh", device.deviceScript(t, bootCheckScript), "start")
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if err := cmd.Run(); err == nil {
		t.Fatal("the boot check was not interrupted")
	}
	if exists(device.app) {
		t.Fatal("the first rename should have moved the incomplete application away")
	}

	device.boot(t)
	if got := treeVersion(t, device.app); got != "1.0.0" {
		t.Fatalf("version after boot = %s", got)
	}
}

// TestBootCheckLeavesApplicationsAlone covers states that must not be taken for
// an interrupted update. A complete backup of another version is present in all
// of them.
func TestBootCheckLeavesApplicationsAlone(t *testing.T) {
	tests := map[string]func(t *testing.T, app string){
		"installed": func(t *testing.T, app string) {},
		"migration pending": func(t *testing.T, app string) {
			writeFile(t, filepath.Join(app, "kvm_new_app"), "", 0o644)
		},
		"fresh image": func(t *testing.T, app string) {
			writeFile(t, filepath.Join(app, "kvm_new_app"), "", 0o644)
			writeFile(t, filepath.Join(app, "kvm_new_img"), "", 0o644)
		},
		"installed without a version file": func(t *testing.T, app string) {
			if err := os.Remove(filepath.Join(app, "version")); err != nil {
				t.Fatal(err)
			}
		},
		"files the owner removed": func(t *testing.T, app string) {
			if err := os.RemoveAll(filepath.Join(app, "system")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			device := newFakeDevice(t, "1.0.0", "2.0.0")
			writeApp(t, device.backup, "0.9.0")
			change(t, device.app)

			if output := device.boot(t); output != "" {
				t.Fatalf("boot check reported %q", output)
			}
			data, err := os.ReadFile(filepath.Join(device.app, "server/NanoKVM-Server"))
			if err != nil || !strings.HasSuffix(string(data), "1.0.0") {
				t.Fatalf("application was replaced: %q, %v", data, err)
			}
			if got := treeVersion(t, device.backup); got != "0.9.0" {
				t.Fatalf("backup = %s", got)
			}
		})
	}
}

func TestBootCheckDoesNotUseAnIncompleteBackup(t *testing.T) {
	for _, missing := range []string{"version", "server/NanoKVM-Server", "kvm_system/kvm_system"} {
		t.Run(missing, func(t *testing.T) {
			device := newFakeDevice(t, "1.0.0", "2.0.0")
			writeApp(t, device.backup, "0.9.0")
			if err := os.Remove(filepath.Join(device.backup, missing)); err != nil {
				t.Fatal(err)
			}
			// An empty file is what a power cut leaves of one that was not synced.
			writeFile(t, filepath.Join(device.app, "server/NanoKVM-Server"), "", 0o755)

			if output := device.boot(t); output == "" {
				t.Fatal("the problem was not reported")
			}
			if !exists(filepath.Join(device.app, "version")) || !exists(device.backup) {
				t.Fatal("an incomplete backup replaced the application")
			}
		})
	}
}

func TestPackageModesAreKept(t *testing.T) {
	root := t.TempDir()
	tests := []struct {
		name string
		data string
		mode os.FileMode
		want os.FileMode
	}{
		{"server/web/index.html", "<html>", 0o644, 0o644},
		{"server/web/private", "x", 0o600, 0o600},
		{"server/web/shared", "x", 0o666, 0o644},
		{"server/dl_lib/libkvm.so", "\x7fELF", 0o644, 0o644},
		{"server/dl_lib/libopencv.so.409", "\x7fELF", 0o755, 0o755},
		{"system/firmware/lontium_hdmi.ko", "\x7fELF", 0o644, 0o644},
		{"kvm_new_app", "", 0o644, 0o644},
		{"kvm/res", "0", 0o644, 0o644},
		{"server/NanoKVM-Server", "\x7fELF", 0o644, 0o755},
		{"system/tool/nanokvm_update_edid", "\x7fELF", 0o755, 0o755},
		{"system/init.d/S95nanokvm", "#!/bin/sh\n", 0o600, 0o755},
	}
	for _, test := range tests {
		writeFile(t, filepath.Join(root, test.name), test.data, test.mode)
	}
	if err := normalizePackageModes(root); err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		info, err := os.Stat(filepath.Join(root, test.name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != test.want {
			t.Errorf("%s: mode %o became %o, want %o", test.name, test.mode, got, test.want)
		}
	}
}

func TestUpdateLockIsReleasedWhenTheServerIsNotRestarted(t *testing.T) {
	original := runServiceRestart
	t.Cleanup(func() {
		runServiceRestart = original
		releaseUpdateLock()
	})
	for name, result := range map[string]error{
		"failed":  errors.New("exit status 1"),
		"refused": nil,
	} {
		t.Run(name, func(t *testing.T) {
			if !acquireUpdateLock() {
				t.Fatal("update lock is taken")
			}
			runServiceRestart = func() error {
				if acquireUpdateLock() {
					t.Error("another update could start during the restart")
				}
				return result
			}
			restartServices()
			if !acquireUpdateLock() {
				t.Fatal("updates stay blocked after a restart that did not happen")
			}
			releaseUpdateLock()
		})
	}
}

func TestInstallInitScripts(t *testing.T) {
	device := newFakeDevice(t, "1.0.0", "2.0.0")
	packaged := filepath.Join(device.app, "system/init.d")
	installed := filepath.Join(device.root, "etc/init.d")
	for _, name := range []string{"S01fs", "S02kvmapp", "S50sshd"} {
		writeFile(t, filepath.Join(packaged, name), "#!/bin/sh\n# new\n", 0o755)
	}
	writeFile(t, filepath.Join(installed, "S01fs"), "", 0o755)
	writeFile(t, filepath.Join(installed, "S50sshd"), "#!/bin/sh\n# old\n", 0o644)
	// Left behind by an interrupted run.
	writeFile(t, filepath.Join(installed, ".S01fs.new"), "#!/bin/sh\n# cut sh", 0o600)

	script := device.deviceScript(t, installInitScripts)
	if output, err := exec.Command("sh", script, "S01fs", "S02kvmapp", "S50sshd").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}

	modes := map[string]fs.FileMode{"S01fs": 0o755, "S02kvmapp": 0o755, "S50sshd": 0o644}
	entries, err := os.ReadDir(installed)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(modes) {
		t.Fatalf("unexpected files in init.d: %v", entries)
	}
	for name, mode := range modes {
		data, err := os.ReadFile(filepath.Join(installed, name))
		if err != nil || string(data) != "#!/bin/sh\n# new\n" {
			t.Errorf("%s = %q, %v", name, data, err)
		}
		info, err := os.Stat(filepath.Join(installed, name))
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s mode = %v, %v; want %o", name, info.Mode(), err, mode)
		}
	}

	// A script the package does not have fails before anything is replaced.
	writeFile(t, filepath.Join(packaged, "S01fs"), "#!/bin/sh\n# newer\n", 0o755)
	if err := exec.Command("sh", script, "S01fs", "S99missing").Run(); err == nil {
		t.Fatal("a missing script was not reported")
	}
	data, err := os.ReadFile(filepath.Join(installed, "S01fs"))
	if err != nil || string(data) != "#!/bin/sh\n# new\n" {
		t.Fatalf("S01fs = %q, %v", data, err)
	}
}
