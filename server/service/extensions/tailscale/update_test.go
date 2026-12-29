package tailscale

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// In these tests a program consists of its version, a space and its name.
func fakeVersionOf(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	version, _, _ := strings.Cut(string(content), " ")
	return version, nil
}

// fakeDaemon runs the program that is in place when it is restarted.
type fakeDaemon struct {
	path     string
	disabled bool
	running  string            // its version, empty if it does not run
	broken   string            // a version that does not start
	states   map[string]string // the state after a start, by version
	starting int               // for so many requests it only says that it starts

	restarts int
	onStatus func()
}

func (d *fakeDaemon) Enabled() bool { return !d.disabled }

func (d *fakeDaemon) Restart() error {
	d.restarts++
	version, err := fakeVersionOf(d.path)
	if err != nil {
		return err
	}
	d.running = version
	if version == d.broken {
		d.running = ""
	}
	return nil
}

func (d *fakeDaemon) Status() (*TsStatus, error) {
	if d.onStatus != nil {
		d.onStatus()
	}
	if d.running == "" {
		return nil, errors.New("no daemon")
	}
	state := "Running"
	if d.starting > 0 {
		d.starting--
		state = "Starting"
	} else if other, ok := d.states[d.running]; ok {
		state = other
	}
	return &TsStatus{Version: d.running + "-t62b8bf6a0-g3c35ee987", BackendState: state}, nil
}

// newTestUpdate has version 1.0.0 installed and running, and offers 1.2.3.
func newTestUpdate(t *testing.T) (*installer, *fakeDaemon) {
	t.Helper()
	entries := validEntries()
	for n, entry := range entries {
		if entry.body == "client" || entry.body == "daemon" {
			entries[n].body = "1.2.3 " + entry.body
		}
	}
	content := buildArchive(t, entries)
	i := newTestInstaller(t, content, serve(content))
	i.previous = i.workspace + "-previous"
	i.versionOf = fakeVersionOf
	i.readyTimeout = 50 * time.Millisecond
	i.readyPause = time.Millisecond

	installPrograms(t, i, "1.0.0", "1.0.0")
	d := &fakeDaemon{path: i.tailscaledPath, running: "1.0.0"}
	i.daemon = d
	return i, d
}

func installPrograms(t *testing.T, i *installer, client, server string) {
	t.Helper()
	for path, content := range map[string]string{i.tailscalePath: client + " client", i.tailscaledPath: server + " daemon"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		// Programs that the running daemon uses are never written to.
		_ = os.Remove(path)
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// assertInstalled also checks that nothing else is left.
func assertInstalled(t *testing.T, i *installer, version string) {
	t.Helper()
	for path, want := range map[string]string{i.tailscalePath: version + " client", i.tailscaledPath: version + " daemon"} {
		content, err := os.ReadFile(path)
		if err != nil || string(content) != want {
			t.Fatalf("%s holds %q, %v, want %q", path, content, err, want)
		}
		if info, err := os.Stat(path); err != nil || info.Mode() != 0o755 {
			t.Fatalf("%s has mode %v, %v", path, info.Mode(), err)
		}
	}
	root := filepath.Dir(i.workspace)
	if files := strings.Fields(listFiles(t, root)); len(files) != 2 {
		t.Fatalf("files left behind: %v", files)
	}
	for _, path := range []string{i.workspace, i.previous, i.previous + ".new"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s is still there: %v", path, err)
		}
	}
	if i.updating.Load() || !i.inUse.TryLock() {
		t.Fatal("the update did not end")
	}
	i.inUse.Unlock()
}

func TestUpdateReplacesBothPrograms(t *testing.T) {
	i, d := newTestUpdate(t)
	d.starting = 3
	d.onStatus = func() {
		if !i.updating.Load() {
			t.Error("the update is not announced")
		}
	}

	if err := i.update(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, i, "1.2.3")
	if d.running != "1.2.3" || d.restarts != 1 {
		t.Fatalf("version %q runs after %d restarts", d.running, d.restarts)
	}
}

func TestUpdateKeepsAStoppedServiceStopped(t *testing.T) {
	i, d := newTestUpdate(t)
	d.disabled, d.running = true, ""

	if err := i.update(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, i, "1.2.3")
	if d.restarts != 0 {
		t.Fatal("the service was started")
	}
}

func TestUpdateGoesBackIfTheNewVersionDoesNotWork(t *testing.T) {
	for name, change := range map[string]func(*fakeDaemon){
		"does not start":  func(d *fakeDaemon) { d.broken = "1.2.3" },
		"loses the login": func(d *fakeDaemon) { d.states = map[string]string{"1.2.3": "NeedsLogin"} },
		"has no state":    func(d *fakeDaemon) { d.states = map[string]string{"1.2.3": "NoState"} },
	} {
		t.Run(name, func(t *testing.T) {
			i, d := newTestUpdate(t)
			change(d)

			if err := i.update(context.Background()); err == nil {
				t.Fatal("the update succeeded")
			}
			assertInstalled(t, i, "1.0.0")
			if d.running != "1.0.0" || d.restarts != 2 {
				t.Fatalf("version %q runs after %d restarts", d.running, d.restarts)
			}
		})
	}
}

func TestUpdateAcceptsWhatTheOldVersionSaidToo(t *testing.T) {
	for state, states := range map[string]map[string]string{
		"not logged in":   {"1.0.0": "NeedsLogin", "1.2.3": "NeedsLogin"},
		"no network":      {"1.0.0": "Running", "1.2.3": "Starting"},
		"switched off":    {"1.0.0": "Stopped", "1.2.3": "Stopped"},
		"waits for admin": {"1.0.0": "NeedsMachineAuth", "1.2.3": "NeedsMachineAuth"},
	} {
		t.Run(state, func(t *testing.T) {
			i, d := newTestUpdate(t)
			d.states = states

			if err := i.update(context.Background()); err != nil {
				t.Fatal(err)
			}
			assertInstalled(t, i, "1.2.3")
		})
	}
}

func TestUpdateReplacesOlderVersionsOnly(t *testing.T) {
	for name, test := range map[string]struct {
		client, server string
		updated        bool
	}{
		"older":              {"1.2.2", "1.2.2", true},
		"much older":         {"0.99.99", "0.99.99", true},
		"mixed":              {"1.2.3", "1.0.0", true},
		"same":               {"1.2.3", "1.2.3", false},
		"newer":              {"1.2.4", "1.2.4", false},
		"newer by number":    {"1.10.0", "1.10.0", false},
		"one of them newer":  {"1.0.0", "1.3.0", false},
		"not a version":      {"unknown", "unknown", false},
		"one of them not so": {"1.0.0", "unknown", false},
	} {
		t.Run(name, func(t *testing.T) {
			i, d := newTestUpdate(t)
			installPrograms(t, i, test.client, test.server)

			if got := i.isOutdated(); got != test.updated {
				t.Fatalf("outdated: %v", got)
			}
			if err := i.update(context.Background()); err != nil {
				t.Fatal(err)
			}
			if updated := d.restarts > 0; updated != test.updated {
				t.Fatalf("updated: %v", updated)
			}
			if version, _ := fakeVersionOf(i.tailscaledPath); !test.updated && version != test.server {
				t.Fatalf("version %s was replaced", test.server)
			}
		})
	}
}

func TestUpdateChangesNothingWithoutAGoodDownload(t *testing.T) {
	for name, change := range map[string]func(*installer){
		"wrong checksum": func(i *installer) { i.release.sha256 = strings.Repeat("0", 64) },
		"wrong version": func(i *installer) {
			i.versionOf = func(path string) (string, error) {
				if strings.HasPrefix(path, i.workspace) {
					return "1.2.4", nil
				}
				return fakeVersionOf(path)
			}
		},
		"does not run": func(i *installer) {
			i.versionOf = func(path string) (string, error) {
				if path == filepath.Join(i.workspace, "tailscaled") {
					return "", errors.New("exec format error")
				}
				return fakeVersionOf(path)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			i, d := newTestUpdate(t)
			change(i)

			if err := i.update(context.Background()); err == nil {
				t.Fatal("the update succeeded")
			}
			assertInstalled(t, i, "1.0.0")
			if d.restarts != 0 {
				t.Fatal("the service was restarted")
			}
		})
	}
}

func TestUpdateDoesNotBringBackAnUninstalledTailscale(t *testing.T) {
	i, d := newTestUpdate(t)
	download := i.versionOf
	i.versionOf = func(path string) (string, error) {
		if path == filepath.Join(i.workspace, "tailscaled") { // the last step before the exchange
			_ = os.Remove(i.tailscalePath)
			_ = os.Remove(i.tailscaledPath)
		}
		return download(path)
	}

	if err := i.update(context.Background()); !errors.Is(err, errNotInstalled) {
		t.Fatalf("got error %v", err)
	}
	assertNothingInstalled(t, i)
	if d.restarts != 0 {
		t.Fatal("the service was restarted")
	}
	if err := i.update(context.Background()); !errors.Is(err, errNotInstalled) {
		t.Fatalf("got error %v", err)
	}
}

func TestUpdateIsNotStartedForACallerThatIsGone(t *testing.T) {
	i, d := newTestUpdate(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := i.update(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v", err)
	}
	assertInstalled(t, i, "1.0.0")
	if d.restarts != 0 {
		t.Fatal("the service was restarted")
	}
}

// copyTree copies the files as a power loss would leave them, with their links.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	copies := make(map[string]os.FileInfo)
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		target := to + strings.TrimPrefix(path, from)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		for other, otherInfo := range copies {
			if os.SameFile(info, otherInfo) {
				return os.Link(other, target)
			}
		}
		copies[target] = info
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, info.Mode())
	})
	if err != nil {
		t.Fatal(err)
	}
}

// An update of a running service that is logged in, cut off at every step that
// has to reach the disk. Afterwards the server starts again.
func TestInterruptedUpdateLeavesAWorkingTailscale(t *testing.T) {
	releases := map[string]func(*fakeDaemon){
		"good":            func(*fakeDaemon) {},
		"does not start":  func(d *fakeDaemon) { d.broken = "1.2.3" },
		"loses the login": func(d *fakeDaemon) { d.states = map[string]string{"1.2.3": "NeedsLogin"} },
	}
	for release, change := range releases {
		for _, powerLoss := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, power loss %v", release, powerLoss), func(t *testing.T) {
				results := make(map[string]int)
				for n, step := range updateSteps(t, change, release == "good") {
					root := step.root
					i := &installer{
						workspace:      filepath.Join(root, "workspace"),
						previous:       filepath.Join(root, "workspace-previous"),
						tailscalePath:  filepath.Join(root, "usr/bin/tailscale"),
						tailscaledPath: filepath.Join(root, "usr/sbin/tailscaled"),
						versionOf:      fakeVersionOf,
						readyTimeout:   20 * time.Millisecond,
						readyPause:     time.Millisecond,
					}
					d := &fakeDaemon{path: i.tailscaledPath, running: step.running}
					change(d)
					i.daemon = d

					if _, err := fakeVersionOf(i.tailscalePath); err != nil {
						t.Fatalf("step %d: %s", n, err)
					}
					if powerLoss { // The boot starts the daemon that is in place.
						if err := d.Restart(); err != nil {
							t.Fatalf("step %d: %s", n, err)
						}
					}
					i.finishInterruptedUpdate()

					_ = os.RemoveAll(i.workspace) // An interrupted download stays until the next one.
					version, _ := fakeVersionOf(i.tailscaledPath)
					assertInstalled(t, i, version)
					if d.running != version || version != "1.0.0" && release != "good" {
						t.Fatalf("step %d: %s is installed and %q runs", n, version, d.running)
					}
					results[version]++
				}

				t.Logf("results: %v", results)
				if results["1.0.0"] < 3 || release == "good" && results["1.2.3"] < 2 {
					t.Fatalf("unexpected results: %v", results)
				}
			})
		}
	}
}

type updateStep struct {
	root    string // of a copy of the files
	running string // the version that runs
}

// updateSteps runs an update and returns what it left at each step.
func updateSteps(t *testing.T, change func(*fakeDaemon), works bool) []updateStep {
	t.Helper()
	i, d := newTestUpdate(t)
	change(d)
	root := filepath.Dir(i.workspace)

	var steps []updateStep
	snapshot := func() {
		target := t.TempDir()
		copyTree(t, root, target)
		steps = append(steps, updateStep{root: target, running: d.running})
	}
	sync := syncDirectory
	defer func() { syncDirectory = sync }()
	syncDirectory = func(path string) error {
		snapshot()
		return sync(path)
	}
	d.onStatus = snapshot
	i.readyTimeout = 20 * time.Millisecond

	if err := i.update(context.Background()); (err == nil) != works {
		t.Fatalf("got error %v", err)
	}
	return steps
}

func TestFinishInterruptedUpdateDoesNothingWithoutOne(t *testing.T) {
	i, d := newTestUpdate(t)
	installPrograms(t, i, "1.0.0", "1.1.0") // somebody's own mix
	i.finishInterruptedUpdate()
	if version, _ := fakeVersionOf(i.tailscaledPath); version != "1.1.0" || d.restarts != 0 {
		t.Fatalf("version %s after %d restarts", version, d.restarts)
	}
}

func TestProgramVersions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tailscaled")
	write := func(version string) {
		t.Helper()
		script := "#!/bin/sh\necho x >> '" + dir + "/log'\necho '" + version + "'\necho '  tailscale commit: 62b8bf6a'\n"
		if err := os.WriteFile(path+".new", []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
	}

	var versions programVersions
	if _, err := versions.of(path); err == nil {
		t.Fatal("a missing program has a version")
	}
	for n, version := range []string{"1.80.2", "1.80.2", "1.106.6"} {
		if n != 1 {
			write(version)
		}
		if got, err := versions.of(path); err != nil || got != version {
			t.Fatalf("got %q, %v, want %q", got, err, version)
		}
	}
	if log, _ := os.ReadFile(dir + "/log"); len(log) != 2*len("x\n") {
		t.Fatalf("the programs ran %d times, want 2", len(log)/2)
	}
}

func TestRequestsAreRefusedWhileProgramsAreReplaced(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var calls atomic.Int32
	router := gin.New()
	router.POST("/stop", NewService().RefuseDuringUpdate, func(c *gin.Context) {
		calls.Add(1)
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})
	stop := func() string {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/stop", nil))
		return recorder.Body.String()
	}

	defaultInstaller.inUse.Lock()
	if body := stop(); calls.Load() != 0 || !strings.Contains(body, "being updated") {
		t.Fatalf("%d calls, answer %s", calls.Load(), body)
	}
	defaultInstaller.inUse.Unlock()
	if body := stop(); calls.Load() != 1 {
		t.Fatalf("refused afterwards: %s", body)
	}
	if !defaultInstaller.inUse.TryLock() {
		t.Fatal("the request did not end")
	}
	defaultInstaller.inUse.Unlock()
}

func TestCameTo(t *testing.T) {
	addresses := []string{"100.101.102.103", "fd7a:115c:a1e0::1"}
	for local, want := range map[string]bool{
		"100.101.102.103": true, "::ffff:100.101.102.103": true, "fd7a:115c:a1e0::1": true,
		"192.168.1.5": false, "100.101.102.104": false,
	} {
		ctx := context.WithValue(context.Background(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(local)})
		if got := cameTo(httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), addresses); got != want {
			t.Errorf("%s: got %v", local, got)
		}
	}
	if cameTo(httptest.NewRequest(http.MethodGet, "/", nil), addresses) {
		t.Error("a request without an address came over Tailscale")
	}
}
