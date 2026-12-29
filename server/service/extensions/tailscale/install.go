package tailscale

import (
	"NanoKVM-Server/utils"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	DownloadURL = "https://pkgs.tailscale.com/stable"
	Workspace   = "/root/.tailscale"
	// Previous holds the old programs during an update.
	Previous = "/root/.tailscale-previous"

	// downloadTimeout leaves a slow connection enough time for the archive.
	// stallTimeout ends a dead one much sooner, because the next attempt has to
	// wait for it.
	downloadTimeout = 20 * time.Minute
	stallTimeout    = time.Minute
)

var errStalled = errors.New("no data received in time")

type installer struct {
	mutex sync.Mutex
	// updating is set from the download of an update to its end.
	updating atomic.Bool
	// inUse is locked while an update replaces the programs, and read-locked by
	// every request that acts on the service.
	inUse sync.RWMutex

	client       *http.Client
	stallTimeout time.Duration
	downloadURL  string
	release      release

	workspace      string
	previous       string
	tailscalePath  string
	tailscaledPath string

	daemon       daemon
	versionOf    func(path string) (string, error)
	readyTimeout time.Duration
	readyPause   time.Duration
}

var defaultInstaller = &installer{
	client:         utils.NewUpdateHTTPClient(downloadTimeout),
	stallTimeout:   stallTimeout,
	downloadURL:    DownloadURL,
	release:        pinnedRelease,
	workspace:      Workspace,
	previous:       Previous,
	tailscalePath:  TailscalePath,
	tailscaledPath: TailscaledPath,
	daemon:         NewCli(),
	versionOf:      new(programVersions).of,
	readyTimeout:   readyTimeout,
	readyPause:     readyPause,
}

func isInstalled() bool {
	return defaultInstaller.isInstalled()
}

func (i *installer) isInstalled() bool {
	_, err1 := os.Stat(i.tailscalePath)
	_, err2 := os.Stat(i.tailscaledPath)

	return err1 == nil && err2 == nil
}

// installIfMissing installs the pinned release unless Tailscale is there
// already, whatever its version, and reports whether it did. Calls run one at a
// time. A caller that is gone by its turn is dropped, but an install that has
// started is finished without its caller: the browser may give up first.
func (i *installer) installIfMissing(caller context.Context) (bool, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	if i.isInstalled() {
		return false, nil
	}
	if err := caller.Err(); err != nil {
		return false, err
	}

	if err := i.install(); err != nil {
		return false, err
	}
	return true, nil
}

func (i *installer) install() error {
	defer func() {
		_ = os.RemoveAll(i.workspace)
	}()
	if err := i.fetch(); err != nil {
		return err
	}

	// move
	if err := utils.MoveFile(filepath.Join(i.workspace, "tailscale"), i.tailscalePath); err != nil {
		log.Errorf("failed to move tailscale: %s", err)
		return err
	}

	if err := utils.MoveFile(filepath.Join(i.workspace, "tailscaled"), i.tailscaledPath); err != nil {
		log.Errorf("failed to move tailscaled: %s", err)
		return err
	}

	log.Debugf("install tailscale %s successfully", i.release.version)
	return nil
}

// fetch puts the two programs of the release into the workspace, which the
// caller has to remove.
func (i *installer) fetch() error {
	// An install cut short by a power loss leaves its files behind.
	if err := os.RemoveAll(i.workspace); err != nil {
		log.Errorf("failed to clear tailscale workspace: %s", err)
		return err
	}
	if err := os.Mkdir(i.workspace, 0o700); err != nil {
		log.Errorf("failed to create tailscale workspace: %s", err)
		return err
	}

	if err := ensureSpace(i.workspace, uint64(i.release.size+maxUnpackedBytes)); err != nil {
		log.Errorf("failed to install tailscale: %s", err)
		return err
	}

	tarFile := filepath.Join(i.workspace, i.release.name()+".tgz")

	// download
	if err := i.download(tarFile); err != nil {
		log.Errorf("failed to download tailscale: %s", err)
		return err
	}

	// decompress
	if err := extractBinaries(tarFile, i.release.name(), i.workspace); err != nil {
		log.Errorf("failed to decompress tailscale: %s", err)
		return err
	}
	return os.Remove(tarFile)
}

// download stores the archive at target and returns an error unless its size
// and checksum are those of the release.
func (i *installer) download(target string) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	stall := time.AfterFunc(i.stallTimeout, func() { cancel(errStalled) })
	defer stall.Stop()

	url := fmt.Sprintf("%s/%s.tgz", i.downloadURL, i.release.name())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := i.client.Do(req)
	if err != nil {
		return errors.Join(err, context.Cause(ctx))
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != i.release.size {
		return fmt.Errorf("archive has %d bytes, expected %d", resp.ContentLength, i.release.size)
	}

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
	}()

	hash := sha256.New()
	body := &stallReader{reader: resp.Body, timer: stall, timeout: i.stallTimeout}
	written, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(body, i.release.size+1))
	if err != nil {
		return errors.Join(err, context.Cause(ctx))
	}
	if written != i.release.size {
		return fmt.Errorf("archive does not have the expected %d bytes", i.release.size)
	}
	if sum := hex.EncodeToString(hash.Sum(nil)); sum != i.release.sha256 {
		return fmt.Errorf("archive has SHA-256 %s, expected %s", sum, i.release.sha256)
	}
	return out.Close()
}

// stallReader puts the timer off each time data arrives.
type stallReader struct {
	reader  io.Reader
	timer   *time.Timer
	timeout time.Duration
}

func (r *stallReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.timer.Reset(r.timeout)
	}
	return n, err
}

func ensureSpace(path string, required uint64) error {
	_, available, err := utils.Statfs(path)
	if err != nil {
		return err
	}
	if available < required {
		return fmt.Errorf("not enough free space: need %d MiB, %d MiB available", required>>20, available>>20)
	}
	return nil
}
