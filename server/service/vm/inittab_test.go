package vm

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/utils"
)

// A test that forgets to replace these must not reach the machine it runs on.
func init() {
	SwapFile, InittabPath, TempInittab = "/swapfile", "/nonexistent/inittab", "/nonexistent/temp"
	runSwapCommand = func(name string, _ ...string) error {
		panic("test would run " + name)
	}
}

const testInittab = "# /etc/inittab\n" +
	"::sysinit:/bin/mount -t proc proc /proc\n" +
	"::sysinit:/sbin/swapon -a\n" +
	"si12::sysinit:/sbin/swapon /data/swapfile\n" +
	"# si11::sysinit:/sbin/swapon /swapfile\n" +
	"::sysinit:/etc/init.d/rcS\n" +
	"ttyS0::respawn:/sbin/getty -L ttyS0 115200 vt100\n"

const testEntry = "si11::sysinit:/sbin/swapon /swapfile"

// earlierEntry is what earlier versions appended on every change of the size.
const earlierEntry = "\nsi11::sysinit:/sbin/swapon /swapfile"

func countSwapEntries(content string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		if isSwapEntry(line) {
			count++
		}
	}
	return count
}

func TestWithSwapEntry(t *testing.T) {
	custom := "si11::sysinit:/sbin/swapon -p 5 /swapfile\n"
	tests := []struct {
		name    string
		content string
		enabled bool
		want    string
	}{
		{"add", testInittab, true, testInittab + testEntry + "\n"},
		{"add after a last line without a line break", "a", true, "a\n" + testEntry + "\n"},
		{"already there", testInittab + testEntry + "\n", true, testInittab + testEntry + "\n"},
		{"left behind by earlier versions", testInittab + strings.Repeat(earlierEntry, 3), true, testInittab + earlierEntry},
		{"keep an edited entry", testInittab + custom + earlierEntry, true, testInittab + custom},
		{"remove", testInittab + testEntry + "\n", false, testInittab},
		{"remove what earlier versions left behind", testInittab + strings.Repeat(earlierEntry, 3), false, testInittab},
		{"nothing to remove", testInittab, false, testInittab},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := withSwapEntry(test.content, test.enabled)
			if got != test.want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, test.want)
			}
			if again := withSwapEntry(got, test.enabled); again != got {
				t.Fatalf("a second run changed it to:\n%s", again)
			}
		})
	}
}

func TestUpdateInittab(t *testing.T) {
	dir := t.TempDir()
	path, temp := filepath.Join(dir, "inittab"), filepath.Join(dir, ".inittab.tmp")
	if err := os.WriteFile(path, []byte(testInittab), 0o600); err != nil {
		t.Fatal(err)
	}
	// An update that a power cut interrupted.
	if err := os.WriteFile(temp, []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}

	for range 3 {
		if err := updateInittab(path, temp, true); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := countSwapEntries(string(content)); got != 1 || !strings.HasPrefix(string(content), testInittab) {
		t.Fatalf("%d entries in:\n%s", got, content)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}

	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := updateInittab(path, temp, true); err != nil {
		t.Fatal(err)
	}
	if after, err := os.Stat(path); err != nil || !os.SameFile(before, after) {
		t.Fatalf("a correct file was replaced: %v", err)
	}

	if err := updateInittab(path, temp, false); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != testInittab {
		t.Fatalf("not restored: %v\n%s", err, content)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("left behind: %v, %v", entries, err)
	}
}

func TestUpdateInittabKeepsTheFileOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "inittab")
	if err := os.WriteFile(path, []byte(testInittab), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := updateInittab(path, filepath.Join(dir, "missing", "temp"), true); err == nil {
		t.Fatal("no error without a temporary file")
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != testInittab {
		t.Fatalf("the file changed: %v\n%s", err, content)
	}

	// An inittab with nothing but the swap entry would not start the system.
	missing := filepath.Join(dir, "none")
	if err := updateInittab(missing, filepath.Join(dir, "temp"), true); err == nil {
		t.Fatal("a missing inittab was created")
	}
	if err := updateInittab(missing, filepath.Join(dir, "temp"), false); err != nil {
		t.Fatalf("removing the entry from a missing file: %v", err)
	}
}

func TestMemoryLimitHandlerRefusesOutOfRange(t *testing.T) {
	previousFile, previousLimit := utils.GoMemLimitFile, debug.SetMemoryLimit(-1)
	utils.GoMemLimitFile = filepath.Join(t.TempDir(), "GOMEMLIMIT")
	t.Cleanup(func() {
		utils.GoMemLimitFile = previousFile
		debug.SetMemoryLimit(previousLimit)
	})

	router := gin.New()
	router.POST("/memory", NewService().SetMemoryLimit)
	for _, limit := range []int64{-1, 0, 49, 1025} {
		if response := serve(t, router, jsonRequest(t, "POST", "/memory", gin.H{"enabled": true, "limit": limit})); response.Code != -1 {
			t.Errorf("limit %d: %+v", limit, response)
		}
	}
	if utils.IsGoMemLimitExist() {
		t.Fatal("a refused limit was saved")
	}

	// The settings page sends 75 to turn it on and 0 to turn it off.
	for _, body := range []gin.H{{"enabled": true, "limit": 75}, {"enabled": false, "limit": 0}} {
		if response := serve(t, router, jsonRequest(t, "POST", "/memory", body)); response.Code != 0 {
			t.Errorf("%v: %+v", body, response)
		}
	}
}

// fakeSwap replaces the paths and the commands of the swap settings. It returns
// the commands that were run; failing names the one that fails.
func fakeSwap(t *testing.T, failing *string) *[]string {
	t.Helper()
	previousFile, previousInittab, previousTemp, previousRun := SwapFile, InittabPath, TempInittab, runSwapCommand
	t.Cleanup(func() {
		SwapFile, InittabPath, TempInittab, runSwapCommand = previousFile, previousInittab, previousTemp, previousRun
	})

	dir := t.TempDir()
	SwapFile, InittabPath, TempInittab = filepath.Join(dir, "swapfile"), filepath.Join(dir, "inittab"), filepath.Join(dir, "temp")
	if err := os.WriteFile(InittabPath, []byte(testInittab), 0o644); err != nil {
		t.Fatal(err)
	}

	var commands []string
	runSwapCommand = func(name string, args ...string) error {
		commands = append(commands, name)
		if name == *failing {
			return errors.New("failed")
		}
		if name == "fallocate" {
			size, err := strconv.ParseInt(strings.TrimSuffix(args[1], "M"), 10, 64)
			if err != nil {
				return err
			}
			if err := os.WriteFile(SwapFile, nil, 0o600); err != nil {
				return err
			}
			return os.Truncate(SwapFile, size<<20)
		}
		return nil
	}
	return &commands
}

func TestSetSwap(t *testing.T) {
	failing := ""
	commands := fakeSwap(t, &failing)
	router := gin.New()
	router.POST("/swap", NewService().SetSwap)

	set := func(size int64, wantCode int, wantSize int64, wantEntries int) {
		t.Helper()
		*commands = nil
		response := serve(t, router, jsonRequest(t, "POST", "/swap", gin.H{"size": size}))
		if response.Code != wantCode {
			t.Fatalf("size %d: %+v, want code %d", size, response, wantCode)
		}
		content, err := os.ReadFile(InittabPath)
		if err != nil {
			t.Fatal(err)
		}
		if got := getSwapSize(); got != wantSize {
			t.Fatalf("size %d: swap file of %d MB, want %d", size, got, wantSize)
		}
		if got := countSwapEntries(string(content)); got != wantEntries {
			t.Fatalf("size %d: %d entries, want %d:\n%s", size, got, wantEntries, content)
		}
	}

	set(-1, -1, 0, 0)
	set(4096, -1, 0, 0)
	if len(*commands) != 0 {
		t.Fatalf("a refused size ran %v", *commands)
	}

	for _, size := range []int64{64, 128, 256, 512} {
		set(size, 0, size, 1)
	}

	// Setting the same size again only repairs what earlier versions left.
	content, err := os.ReadFile(InittabPath)
	if err != nil {
		t.Fatal(err)
	}
	entry := "\nsi11::sysinit:/sbin/swapon " + SwapFile
	if err := os.WriteFile(InittabPath, append(content, strings.Repeat(entry, 3)...), 0o644); err != nil {
		t.Fatal(err)
	}
	set(512, 0, 512, 1)
	if len(*commands) != 0 {
		t.Fatalf("the same size ran %v", *commands)
	}

	// The old swap is still there when it cannot be turned off.
	failing = "swapoff"
	set(64, -4, 512, 1)

	// A file that never became swap must not be reported as swap.
	failing = "mkswap"
	set(64, -4, 0, 0)

	failing = ""
	set(64, 0, 64, 1)
	set(0, 0, 0, 0)
	if content, err := os.ReadFile(InittabPath); err != nil || string(content) != testInittab {
		t.Fatalf("not restored: %v\n%s", err, content)
	}
}
