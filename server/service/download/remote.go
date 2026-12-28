package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// An image can take hours to arrive, so there is no limit on the whole
// transfer. Each step that waits for the server has its own limit instead: a
// download holds the transfer slot, which blocks other transfers and offline
// updates until it ends.
const (
	maxRemoteRedirects = 10

	remoteConnectTimeout = 15 * time.Second // name resolution included
	remoteTLSTimeout     = 15 * time.Second
	remoteHeaderTimeout  = time.Minute

	// remoteStartTimeout covers everything up to the final response headers.
	// The limits above apply to each redirect separately, and none of them
	// covers the body of a redirect, which net/http reads.
	remoteStartTimeout = 3 * time.Minute

	// remoteStallTimeout is how long the server may go without sending anything
	// while an image is being received.
	remoteStallTimeout = time.Minute
)

var (
	errRemoteStalled    = errors.New("the server stopped responding")
	errInsecureRedirect = errors.New("refusing redirect from https to http")
)

// remoteSource opens the image a URL names.
type remoteSource struct {
	client       *http.Client
	startTimeout time.Duration
	stallTimeout time.Duration
}

// newRemoteSource returns a source that asks check about every address before
// it connects to it.
func newRemoteSource(check func(netip.AddrPort) error) *remoteSource {
	dialer := &net.Dialer{
		Timeout: remoteConnectTimeout,
		// Control runs for each connection attempt, after name resolution and
		// with the address the socket is about to connect to. That covers
		// redirects and names whose address changes between two lookups.
		Control: func(_, address string, _ syscall.RawConn) error {
			target, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: %q", errAddressRefused, address)
			}
			return check(target)
		},
	}

	return &remoteSource{
		client: &http.Client{
			CheckRedirect: checkRemoteRedirect,
			Transport: &http.Transport{
				// HTTP_PROXY and friends are ignored on purpose: a proxy would
				// connect to addresses that are never checked here.
				Proxy:                 nil,
				DialContext:           dialer.DialContext,
				TLSHandshakeTimeout:   remoteTLSTimeout,
				ResponseHeaderTimeout: remoteHeaderTimeout,
				// Downloads are rare, so an idle connection is only memory.
				DisableKeepAlives: true,
			},
		},
		startTimeout: remoteStartTimeout,
		stallTimeout: remoteStallTimeout,
	}
}

// checkRemoteRedirect is the redirect policy for image downloads. The address
// a redirect leads to is checked when it is dialed.
func checkRemoteRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRemoteRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRemoteRedirects)
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("refusing redirect to a %q URL", req.URL.Scheme)
	}
	if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errInsecureRedirect
	}

	// net/http puts the previous URL here, and its query can be a signature.
	req.Header.Del("Referer")
	return nil
}

// open requests rawURL and returns the final response. Reading its body fails
// with errRemoteStalled when the server goes quiet. The caller closes the body.
func (r *remoteSource) open(ctx context.Context, rawURL string) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(ctx)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel(nil)
		return nil, fmt.Errorf("create download request failed: %w", withoutURL(err))
	}

	timer := time.AfterFunc(r.startTimeout, func() { cancel(errRemoteStalled) })
	resp, err := r.client.Do(req)
	timer.Stop()
	if err != nil {
		err = stallError(ctx, withoutURL(err))
		cancel(nil)
		return nil, fmt.Errorf("download request failed: %w", err)
	}

	resp.Body = newStallGuard(ctx, cancel, resp.Body, r.stallTimeout)
	return resp, nil
}

// stallGuard cancels the request when one read of its body takes longer than
// timeout. The time between two reads does not count: that is this device
// writing to its card.
type stallGuard struct {
	ctx     context.Context
	cancel  context.CancelCauseFunc
	body    io.ReadCloser
	timeout time.Duration
	timer   *time.Timer
}

func newStallGuard(ctx context.Context, cancel context.CancelCauseFunc, body io.ReadCloser, timeout time.Duration) *stallGuard {
	timer := time.AfterFunc(timeout, func() { cancel(errRemoteStalled) })
	timer.Stop()
	return &stallGuard{ctx: ctx, cancel: cancel, body: body, timeout: timeout, timer: timer}
}

func (g *stallGuard) Read(p []byte) (int, error) {
	g.timer.Reset(g.timeout)
	n, err := g.body.Read(p)
	g.timer.Stop()

	if err != nil && err != io.EOF {
		err = stallError(g.ctx, err)
	}
	return n, err
}

func (g *stallGuard) Close() error {
	err := g.body.Close()
	g.cancel(nil)
	return err
}

// stallError replaces the cancellation error of a request that was given up on
// with the reason, so that it is not mistaken for a user cancelling. net/http
// does not promise to report the cause of a cancellation itself.
func stallError(ctx context.Context, err error) error {
	if errors.Is(context.Cause(ctx), errRemoteStalled) {
		return errRemoteStalled
	}
	return err
}

// withoutURL drops the URL that net/http and net/url put in front of an error:
// its query can be a signature, and the error is logged.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}
