package tailscale

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"NanoKVM-Server/utils"
)

// newTestInstaller returns an installer that expects content and gets its
// downloads from handler.
func newTestInstaller(t *testing.T, content []byte, handler http.HandlerFunc) *installer {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	sum := sha256.Sum256(content)
	root := t.TempDir()
	return &installer{
		client:       utils.NewUpdateHTTPClient(10 * time.Second),
		stallTimeout: 10 * time.Second,
		downloadURL:  server.URL + "/stable",
		release: release{
			version: "1.2.3",
			sha256:  hex.EncodeToString(sum[:]),
			size:    int64(len(content)),
		},
		workspace:      filepath.Join(root, "workspace"),
		tailscalePath:  filepath.Join(root, "usr/bin/tailscale"),
		tailscaledPath: filepath.Join(root, "usr/sbin/tailscaled"),
	}
}

func serve(content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(content)
	}
}

func assertNothingInstalled(t *testing.T, i *installer) {
	t.Helper()

	if files := listFiles(t, filepath.Dir(i.workspace)); files != "" {
		t.Fatalf("files left behind: %s", files)
	}
}

func TestPinnedReleaseIsComplete(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(pinnedRelease.version) {
		t.Errorf("invalid version %q", pinnedRelease.version)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(pinnedRelease.sha256) {
		t.Errorf("invalid SHA-256 %q", pinnedRelease.sha256)
	}
	if pinnedRelease.size <= 0 || pinnedRelease.size > maxUnpackedBytes {
		t.Errorf("invalid size %d", pinnedRelease.size)
	}
}

func TestInstallReplacesBothPrograms(t *testing.T) {
	content := buildArchive(t, validEntries())
	i := newTestInstaller(t, content, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stable/tailscale_1.2.3_riscv64.tgz" {
			http.NotFound(w, r)
			return
		}
		serve(content)(w, r)
	})

	// An incomplete installation, and what an interrupted one leaves behind.
	for path, body := range map[string]string{
		i.tailscaledPath:                                          "old daemon",
		filepath.Join(i.workspace, "tailscale"):                   "partial",
		filepath.Join(i.workspace, "tailscale_1.2.3_riscv64.tgz"): "partial",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	installed, err := i.installIfMissing(context.Background())
	if err != nil || !installed {
		t.Fatalf("got %v, %v", installed, err)
	}
	for path, body := range map[string]string{i.tailscalePath: "client", i.tailscaledPath: "daemon"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != body {
			t.Fatalf("%s holds %q, %v", path, got, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode() != 0o755 {
			t.Fatalf("%s has mode %v, %v", path, info.Mode(), err)
		}
	}
	if _, err := os.Stat(i.workspace); !os.IsNotExist(err) {
		t.Fatalf("workspace is still there: %v", err)
	}
}

func TestInstallLeavesAnExistingVersionAlone(t *testing.T) {
	i := newTestInstaller(t, nil, func(http.ResponseWriter, *http.Request) {
		t.Error("something was downloaded")
	})
	for _, path := range []string{i.tailscalePath, i.tailscaledPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("own version"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if installed, err := i.installIfMissing(context.Background()); err != nil || installed {
		t.Fatalf("got %v, %v", installed, err)
	}
	if content, _ := os.ReadFile(i.tailscaledPath); string(content) != "own version" {
		t.Fatalf("the program was replaced with %q", content)
	}
}

func TestInstallRefusesWrongDownloads(t *testing.T) {
	content := buildArchive(t, validEntries())
	tampered := append([]byte(nil), content...)
	tampered[len(tampered)/2] ^= 1
	chunked := func(content []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(content[:1])
			w.(http.Flusher).Flush() // no Content-Length from here on
			_, _ = w.Write(content[1:])
		}
	}

	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"tampered", serve(tampered), "SHA-256"},
		{"another valid archive", serve(buildArchive(t, append(validEntries(),
			testEntry{name: testRoot + "/more", typ: '0', body: "more"}))), "expected"},
		{"too short", serve(content[:len(content)-1]), "expected"},
		{"too long", serve(append(content[:len(content):len(content)], 0)), "expected"},
		{"too short without a length", chunked(content[:len(content)-1]), "expected"},
		{"too long without a length", chunked(append(content[:len(content):len(content)], 0)), "expected"},
		{"connection lost", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(content)))
			_, _ = w.Write(content[:len(content)/2])
		}, "unexpected EOF"},
		{"not found", http.NotFound, "404"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			i := newTestInstaller(t, content, test.handler)
			err := i.install()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got error %v, want %q", err, test.want)
			}
			assertNothingInstalled(t, i)
		})
	}
}

func TestInstallRefusesABadArchiveWithTheRightChecksum(t *testing.T) {
	content := buildArchive(t, append(validEntries(), testEntry{name: "../escape", typ: '0', body: "x"}))
	i := newTestInstaller(t, content, serve(content))

	if err := i.install(); err == nil {
		t.Fatal("the archive was accepted")
	}
	assertNothingInstalled(t, i)
}

func TestInstallGivesUpOnAStalledDownload(t *testing.T) {
	content := buildArchive(t, validEntries())
	for name, start := range map[string]int{"before the answer": 0, "in the middle": len(content) / 2} {
		t.Run(name, func(t *testing.T) {
			i := newTestInstaller(t, content, func(w http.ResponseWriter, r *http.Request) {
				if start > 0 {
					w.Header().Set("Content-Length", strconv.Itoa(len(content)))
					_, _ = w.Write(content[:start])
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			})
			i.stallTimeout = 100 * time.Millisecond

			if err := i.install(); !errors.Is(err, errStalled) {
				t.Fatalf("got error %v", err)
			}
			assertNothingInstalled(t, i)
		})
	}
}

func TestInstallKeepsASlowDownload(t *testing.T) {
	content := buildArchive(t, validEntries())
	i := newTestInstaller(t, content, func(w http.ResponseWriter, _ *http.Request) {
		for start := 0; start < len(content); start += len(content)/5 + 1 {
			_, _ = w.Write(content[start:min(start+len(content)/5+1, len(content))])
			w.(http.Flusher).Flush()
			time.Sleep(400 * time.Millisecond)
		}
	})
	// Less than the whole download takes, more than any pause in it.
	i.stallTimeout = 1500 * time.Millisecond

	if err := i.install(); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentInstallsDownloadOnce(t *testing.T) {
	content := buildArchive(t, validEntries())
	var downloads atomic.Int32
	i := newTestInstaller(t, content, func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		time.Sleep(50 * time.Millisecond)
		serve(content)(w, r)
	})

	var installs atomic.Int32
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			installed, err := i.installIfMissing(context.Background())
			if err != nil {
				t.Error(err)
			}
			if installed {
				installs.Add(1)
			}
		})
	}
	group.Wait()

	if downloads.Load() != 1 || installs.Load() != 1 {
		t.Fatalf("%d downloads and %d installs", downloads.Load(), installs.Load())
	}
}

func TestInstallIsNotStartedForACallerThatIsGone(t *testing.T) {
	i := newTestInstaller(t, nil, func(http.ResponseWriter, *http.Request) {
		t.Error("something was downloaded")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if installed, err := i.installIfMissing(ctx); installed || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v", installed, err)
	}
}

func TestEnsureSpaceRefusesMoreThanIsFree(t *testing.T) {
	if err := ensureSpace(t.TempDir(), 1<<62); err == nil {
		t.Fatal("4 EiB were available")
	}
}
