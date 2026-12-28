package vm

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	// maxScriptSize leaves room for scripts that carry a payload, such as
	// self-extracting installers.
	maxScriptSize = 10 << 20
	// maxAutostartSize bounds a script typed into the settings page.
	maxAutostartSize = 1 << 20
)

var (
	errScriptName    = errors.New("invalid script name")
	errScriptTimeout = errors.New("script stopped: it ran for too long, run it in the background instead")
	errScriptOutput  = errors.New("script stopped: too much output, write it to a file instead")
)

// scriptLimits bounds a script whose output a client is waiting for.
type scriptLimits struct {
	timeout time.Duration
	output  int
	// grace is how long to wait for more output after the script itself has
	// ended, when a program it left in the background still holds the output.
	grace time.Duration
}

var foregroundLimits = scriptLimits{
	timeout: 10 * time.Minute,
	output:  4 << 20,
	grace:   10 * time.Second,
}

// scriptFile returns the path of a file in directory. The name comes from a
// request, so it has to be a plain file name: a name that leads anywhere else
// is refused rather than reduced to its last part, which would act on a
// different file than the one that was asked for.
func scriptFile(directory, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return "", errScriptName
	}

	return filepath.Join(directory, name), nil
}

// removeScriptFile deletes a script, or the link to one, but never a directory.
func removeScriptFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}

	return os.Remove(path)
}

// startScript starts a script in a process group of its own, without a shell in
// between. A nil output discards what the script prints.
func startScript(path string, output *os.File) (*exec.Cmd, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}

	start := func(name string, args ...string) (*exec.Cmd, error) {
		cmd := exec.Command(name, args...)
		if output != nil {
			cmd.Stdout = output
			cmd.Stderr = output
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		return cmd, cmd.Start()
	}

	if strings.HasSuffix(strings.ToLower(path), ".py") {
		return start("python", path)
	}

	cmd, err := start(path)
	if errors.Is(err, syscall.ENOEXEC) {
		// The kernel cannot run a script without an interpreter line. A shell
		// that is asked to run one interprets the file itself.
		return start("sh", path)
	}
	return cmd, err
}

// runScriptInBackground starts a script and leaves it running, without a time
// limit: it is the way to run something that is meant to stay.
func runScriptInBackground(path string) error {
	cmd, err := startScript(path, nil)
	if err != nil {
		return err
	}

	go func() {
		if err := cmd.Wait(); err != nil {
			log.Errorf("run script %s in background failed: %s", path, err)
		}
	}()

	return nil
}

// runScriptInForeground runs a script to its end and returns what it printed. A
// script that exceeds the limits is killed together with everything in its
// process group. Programs that a finished script left in the background are not
// the script anymore and keep running.
func runScriptInForeground(path string, limits scriptLimits) (string, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}

	cmd, err := startScript(path, writer)
	_ = writer.Close()
	if err != nil {
		_ = reader.Close()
		return "", err
	}

	output := newScriptOutput(limits.output)
	drained := make(chan struct{})
	go func() {
		// This reads on until the last writer is gone, even after the answer was
		// sent, because closing the pipe would kill a program that was left in
		// the background at its next write.
		_, _ = io.Copy(output, reader)
		_ = reader.Close()
		close(drained)
	}()

	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
	}()

	timeout := time.NewTimer(limits.timeout)
	defer timeout.Stop()

	select {
	case err := <-exited:
		grace := time.NewTimer(limits.grace)
		defer grace.Stop()

		select {
		case <-drained:
		case <-output.full:
		case <-grace.C:
		}

		text, complete := output.take()
		if err == nil && !complete {
			err = errScriptOutput
		}
		return text, err
	case <-output.full:
		err = errScriptOutput
	case <-timeout.C:
		err = errScriptTimeout
	}

	if killErr := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); killErr != nil {
		log.Errorf("failed to kill script %s: %s", path, killErr)
	}
	text, _ := output.take()

	return text, err
}

// scriptOutput keeps the first bytes a script prints and discards the rest.
type scriptOutput struct {
	mutex     sync.Mutex
	data      []byte
	limit     int
	truncated bool
	full      chan struct{} // closed when output had to be discarded
}

func newScriptOutput(limit int) *scriptOutput {
	return &scriptOutput{
		limit: limit,
		full:  make(chan struct{}),
	}
}

func (o *scriptOutput) Write(data []byte) (int, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()

	keep := min(len(data), o.limit-len(o.data))
	o.data = append(o.data, data[:keep]...)
	if keep < len(data) && !o.truncated {
		o.truncated = true
		close(o.full)
	}

	return len(data), nil
}

// take returns the output so far and whether nothing is missing from it. The
// buffer is released: whatever is written from now on is discarded.
func (o *scriptOutput) take() (string, bool) {
	o.mutex.Lock()
	defer o.mutex.Unlock()

	text := string(o.data)
	complete := !o.truncated
	o.data = nil
	o.limit = 0

	return text, complete
}
