package vm

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/proto"
)

const kvmapp = "../../../kvmapp"

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestIsSSHEnabledNeedsTheMarker(t *testing.T) {
	root := t.TempDir()
	enable, stop := filepath.Join(root, "ssh_enabled"), filepath.Join(root, "ssh_stop")

	if isSSHEnabled(enable, stop) {
		t.Fatal("SSH counts as enabled without any marker")
	}
	writeTestFile(t, enable, "")
	if !isSSHEnabled(enable, stop) {
		t.Fatal("SSH counts as disabled with the marker")
	}
	writeTestFile(t, stop, "")
	if isSSHEnabled(enable, stop) {
		t.Fatal("SSH counts as enabled although ssh_stop exists")
	}
}

func TestRootHasKnownPassword(t *testing.T) {
	const others = "daemon:*:::::::\nroots:$1$ab$JvJAtZ.DQHwARgaHta/Jl1:::::::\n"

	tests := []struct {
		name, shadow string
		want         bool
	}{
		{"stock password", others + "root:$5$oX2bqb1zN9fJvQeR$BjI2eHObqQrr2PD50Cabyzuyzab9kUedZmwIQ5eAUF/:::::::\n", true},
		{"stock password after a reset", "root:$1$8sFt66rZ$yRr6hNLeeE0JBMlZvESBF/:20000:0:99999:7:::\n", true},
		{"own password", "root:$1$ab$JvJAtZ.DQHwARgaHta/Jl1:::::::\n" + others, false},
		{"no password accepted", "root:*:::::::\n", false},
		{"no password needed", "root::::::::\n", true},
		{"scheme the base system does not use", "root:$y$j9T$salt$hash:::::::\n", false},
		{"no root entry", others, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "shadow")
			writeTestFile(t, path, test.shadow)
			if got := rootHasKnownPassword(path); got != test.want {
				t.Fatalf("rootHasKnownPassword() = %v, want %v", got, test.want)
			}
		})
	}

	if !rootHasKnownPassword(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("an unreadable password file counts as safe")
	}
}

func TestEnableSSHRefusesAKnownRootPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalScript, originalShadow := SSHScript, shadowFile
	defer func() { SSHScript, shadowFile = originalScript, originalShadow }()

	for shadow, want := range map[string]struct {
		code    int
		started bool
	}{
		"root:$1$8sFt66rZ$yRr6hNLeeE0JBMlZvESBF/:::::::\n": {errCodeKnownRootPassword, false},
		"root:$1$ab$JvJAtZ.DQHwARgaHta/Jl1:::::::\n":       {0, true},
	} {
		root := t.TempDir()
		SSHScript, shadowFile = filepath.Join(root, "S50sshd"), filepath.Join(root, "shadow")
		writeTestFile(t, shadowFile, shadow)
		writeTestFile(t, SSHScript, "#!/bin/sh\necho \"$1\" > '"+root+"/action'\n")

		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		(&Service{}).EnableSSH(context)

		var rsp proto.Response
		if err := json.Unmarshal(recorder.Body.Bytes(), &rsp); err != nil {
			t.Fatal(err)
		}
		action, _ := os.ReadFile(filepath.Join(root, "action"))
		if rsp.Code != want.code || (string(action) == "permanent_on\n") != want.started {
			t.Fatalf("shadow %q: code = %d, action = %q", shadow, rsp.Code, action)
		}
	}
}

// The start of every S50sshd before the enable marker existed.
const oldSSHScript = "#!/bin/sh\nif [ -e /etc/kvm/ssh_stop ]; then exit 0; fi\n/usr/sbin/sshd\n"

// needsUnprivilegedUser keeps the scripts of the device away from the machine
// that runs the tests, should one of them reach outside its directory.
func needsUnprivilegedUser(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("runs device scripts, which must not run as root here")
	}
}

// migrateAccess does what kvm_system does with S50sshd during an update.
func migrateAccess(t *testing.T, root string) {
	t.Helper()
	if output, err := exec.Command("sh", filepath.Join(kvmapp, "system/migrate-access.sh"), root).CombinedOutput(); err != nil {
		t.Fatalf("migrate-access.sh: %v\n%s", err, output)
	}
	writeTestFile(t, filepath.Join(root, "etc/init.d/S50sshd"), currentSSHScript(t))
}

func currentSSHScript(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(kvmapp, "system/init.d/S50sshd"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// deviceRoot returns a directory that stands for a device with that S50sshd,
// or without one if installed is empty.
func deviceRoot(t *testing.T, installed string) (root, enable, stop string) {
	t.Helper()
	needsUnprivilegedUser(t)
	root = t.TempDir()
	if installed != "" {
		writeTestFile(t, filepath.Join(root, "etc/init.d/S50sshd"), installed)
	}
	return root, filepath.Join(root, SSHEnableFlag), filepath.Join(root, SSHStopFlag)
}

func TestMigrationKeepsTheSSHStateOfAnUpgradedDevice(t *testing.T) {
	for _, off := range []bool{false, true} {
		root, enable, stop := deviceRoot(t, oldSSHScript)
		if off {
			writeTestFile(t, stop, "")
		}

		// A power cut can leave the old script, or the new one cut short, and
		// makes the migration run again.
		for _, left := range []string{oldSSHScript, "#!/bin/sh\n", "", currentSSHScript(t)} {
			migrateAccess(t, root)
			if got := isSSHEnabled(enable, stop); got == off {
				t.Fatalf("SSH was off = %v before the update, enabled = %v after it", off, got)
			}
			writeTestFile(t, filepath.Join(root, "etc/init.d/S50sshd"), left)
		}
		migrateAccess(t, root)
		if got := isSSHEnabled(enable, stop); got == off {
			t.Fatalf("SSH was off = %v before the update, enabled = %v after the next one", off, got)
		}
	}
}

func TestMigrationNeverTurnsSSHBackOn(t *testing.T) {
	root, enable, stop := deviceRoot(t, oldSSHScript)
	migrateAccess(t, root)

	// What permanent_off leaves behind, and what is left if ssh_stop is lost.
	if err := os.Remove(enable); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		migrateAccess(t, root)
		if isSSHEnabled(enable, stop) || !exists(stop) {
			t.Fatal("an update turned SSH back on")
		}
	}

	// A power cut left the marker of an unfinished migration, and the owner
	// turned SSH off with the old script before the next one.
	root, enable, stop = deviceRoot(t, oldSSHScript)
	writeTestFile(t, enable, "")
	writeTestFile(t, stop, "")
	migrateAccess(t, root)
	if isSSHEnabled(enable, stop) || exists(enable) {
		t.Fatal("an unfinished migration turned SSH back on")
	}
}

func TestMigrationLeavesSSHOffOnANewInstall(t *testing.T) {
	for name, installed := range map[string]string{"flashed image": currentSSHScript(t), "no SSH script": ""} {
		root, enable, stop := deviceRoot(t, installed)
		migrateAccess(t, root)
		if isSSHEnabled(enable, stop) || !exists(stop) {
			t.Fatalf("%s: SSH is on, or would be after a downgrade", name)
		}
	}
}

// sshScript returns a runner for S50sshd that works on root. Every path the
// script uses is moved there, and sshd only records that it was started.
func sshScript(t *testing.T, root string) func(action string) {
	t.Helper()
	needsUnprivilegedUser(t)
	_, body, _ := strings.Cut(currentSSHScript(t), "\n")
	body = regexp.MustCompile(`/(usr|etc|var|boot)/`).ReplaceAllString(body, root+"/$1/")
	body = strings.ReplaceAll(body, "killall sshd", "rm -f "+root+"/running")

	rest := strings.ReplaceAll(body, root+"/", "")
	if found := regexp.MustCompile(`(^|[\s"'=(])/[a-z]+/|killall|reboot`).FindString(strings.ReplaceAll(rest, "/dev/null", "")); found != "" {
		t.Fatalf("S50sshd reaches outside the test directory: %q", found)
	}

	for _, directory := range []string{"etc/kvm", "etc/ssh", "boot", "var/run", "var/lock"} {
		if err := os.MkdirAll(filepath.Join(root, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(root, "usr/bin/ssh-keygen"), "#!/bin/sh\n")
	writeTestFile(t, filepath.Join(root, "usr/sbin/sshd"), "#!/bin/sh\ntouch '"+root+"/running'\n")
	script := filepath.Join(root, "S50sshd")
	writeTestFile(t, script, "#!/bin/sh\n"+body)

	return func(action string) {
		t.Helper()
		if output, err := exec.Command("sh", script, action).CombinedOutput(); err != nil {
			t.Fatalf("S50sshd %s: %v\n%s", action, err, output)
		}
	}
}

func TestSSHScriptStartsOnlyWhenEnabled(t *testing.T) {
	root := t.TempDir()
	run := sshScript(t, root)
	running := filepath.Join(root, "running")
	once := filepath.Join(root, "boot/start_ssh_once")
	boot := func() bool {
		_ = os.Remove(running)
		run("start")
		return exists(running)
	}

	if boot() {
		t.Fatal("SSH starts on a new install")
	}

	writeTestFile(t, once, "")
	if !boot() {
		t.Fatal("start_ssh_once does not start SSH")
	}
	if boot() {
		t.Fatal("start_ssh_once starts SSH more than once")
	}

	run("permanent_on")
	if !exists(running) || !boot() {
		t.Fatal("SSH does not run after it was enabled")
	}
	// Left over from here, it would start SSH after the owner disabled it.
	writeTestFile(t, once, "")
	if !boot() || exists(once) {
		t.Fatal("start_ssh_once is not used up while SSH is enabled")
	}

	run("permanent_off")
	if exists(running) || boot() {
		t.Fatal("SSH runs after it was disabled")
	}
	if !exists(filepath.Join(root, SSHStopFlag)) {
		t.Fatal("SSH would start after a downgrade")
	}
}
