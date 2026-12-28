package tailscale

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// loginTimeout ends a login process that outlives its own --timeout.
const loginTimeout = 11 * time.Minute

// loginProcess is a running "tailscale login". It prints the URL to open and
// then stays until the sign-in is done or its timeout has passed, so a second
// request has to join it instead of starting another one.
type loginProcess struct {
	cancel context.CancelFunc
	ready  chan struct{} // closed when url or err is set
	done   chan struct{} // closed when the process has ended

	url string
	err error
}

var (
	loginMutex   sync.Mutex
	currentLogin *loginProcess
)

func joinLogin() (*loginProcess, error) {
	loginMutex.Lock()
	defer loginMutex.Unlock()

	if currentLogin != nil {
		select {
		case <-currentLogin.done:
		default:
			return currentLogin, nil
		}
	}

	login, err := startLogin()
	if err != nil {
		return nil, err
	}
	currentLogin = login

	return login, nil
}

// cancelLogin ends a login that is still waiting. Its URL is of no use once the
// daemon stops or the device is logged out.
func cancelLogin() {
	loginMutex.Lock()
	defer loginMutex.Unlock()

	if currentLogin == nil {
		return
	}
	currentLogin.cancel()
	<-currentLogin.done
	currentLogin = nil
}

func startLogin() (*loginProcess, error) {
	ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
	cmd := exec.CommandContext(ctx, "tailscale", "login", "--accept-dns=false", "--timeout=10m")

	stderr, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		return nil, err
	}

	login := &loginProcess{
		cancel: cancel,
		ready:  make(chan struct{}),
		done:   make(chan struct{}),
	}
	go login.follow(cmd, stderr)

	return login, nil
}

func (l *loginProcess) follow(cmd *exec.Cmd, stderr io.Reader) {
	defer l.cancel()

	// Reading goes on after the URL was found: the process would be killed by
	// its next message otherwise.
	reader := bufio.NewReader(stderr)
	for {
		line, err := reader.ReadString('\n')
		if l.url == "" && strings.Contains(line, "https") {
			l.url = strings.Join(strings.Fields(line), "")
			close(l.ready)
		}
		if err != nil {
			break
		}
	}

	err := cmd.Wait()
	// A request that is told about the failure may try again at once, so the
	// process has to count as ended by then.
	close(l.done)

	if l.url == "" {
		if err == nil {
			err = errors.New("tailscale login ended without a URL")
		}
		l.err = err
		close(l.ready)
	}
}
