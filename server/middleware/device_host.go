package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/config"

	log "github.com/sirupsen/logrus"
)

const (
	resolvConfFile         = "/etc/resolv.conf"
	tailscaleTimeout       = 3 * time.Second
	tailscaleNamesLifetime = time.Minute
	unknownHostLogInterval = time.Minute
)

// LoginRequired reports whether the request has to carry a session.
//
// With "authentication: disable" everyone is the administrator, but only under
// an address or a name that belongs to this device. A web page can point its own
// domain at the device (DNS rebinding); the browser then treats the page and the
// API as one origin, and Host is the only trace of it. Under any other name the
// normal login applies, so an owner who uses one is asked for a password instead
// of being shut out.
func LoginRequired(request *http.Request) bool {
	conf := config.GetInstance()
	if conf.Authentication != "disable" {
		return true
	}

	host := hostName(request.Host)
	if isDeviceHost(host, conf.Security.AllowedHosts) {
		return false
	}
	unknownHostLog.warn(host)
	return true
}

func isDeviceHost(host string, allowed []string) bool {
	if host == "" {
		return false
	}
	// Rebinding needs a name, so every literal address is safe, including the
	// ones a router or a tunnel maps to this device.
	if _, err := netip.ParseAddr(host); err == nil || host == "localhost" {
		return true
	}
	for _, entry := range allowed {
		if host == allowedHostName(entry) {
			return true
		}
	}
	if own, err := os.Hostname(); err == nil && own != "" {
		if hasDeviceName(host, strings.ToLower(own), searchDomains(resolvConfFile)) {
			return true
		}
	}
	return slices.Contains(tailscale.names(), host)
}

// hasDeviceName accepts the bare hostname, its mDNS name, and the hostname in a
// domain the local network hands out. Any other domain could be the page's own.
func hasDeviceName(host, own string, domains []string) bool {
	if host == own || host == own+".local" {
		return true
	}
	return slices.ContainsFunc(domains, func(domain string) bool {
		return domain != "" && host == own+"."+domain
	})
}

func hostName(value string) string {
	host, _ := splitHostPort(value)
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

// allowedHostName reads an entry of security.allowedHosts, which may have been
// pasted from the address bar.
func allowedHostName(entry string) string {
	if _, rest, found := strings.Cut(entry, "://"); found {
		entry = rest
	}
	entry, _, _ = strings.Cut(entry, "/")
	return hostName(strings.TrimSpace(entry))
}

func searchDomains(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var domains []string
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != "search" && fields[0] != "domain") {
			continue
		}
		for _, domain := range fields[1:] {
			domains = append(domains, strings.ToLower(strings.Trim(domain, ".")))
		}
	}
	return domains
}

// tailscaleNames remembers the MagicDNS name of this device. It is asked for
// only when nothing else matches, and at most once per lifetime whatever the
// answer, because asking starts a process.
type tailscaleNames struct {
	mutex  sync.Mutex
	query  func() ([]byte, error)
	asked  time.Time
	cached []string
}

var tailscale = &tailscaleNames{query: queryTailscale}

func queryTailscale() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tailscaleTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "tailscale", "status", "--json", "--peers=false").Output()
}

func (t *tailscaleNames) names() []string {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if !t.asked.IsZero() && time.Since(t.asked) < tailscaleNamesLifetime {
		return t.cached
	}
	t.cached = nil
	if output, err := t.query(); err == nil {
		t.cached = parseTailscaleNames(output)
	}
	t.asked = time.Now()
	return t.cached
}

func parseTailscaleNames(output []byte) []string {
	// A version warning can precede the JSON.
	start := bytes.IndexByte(output, '{')
	if start < 0 {
		return nil
	}
	var status struct {
		Self struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if err := json.Unmarshal(output[start:], &status); err != nil {
		return nil
	}
	full := hostName(status.Self.DNSName)
	if full == "" {
		return nil
	}
	short, _, _ := strings.Cut(full, ".")
	return []string{full, short}
}

// unknownHostWarning tells the owner why a login is asked for. The console polls
// the API, so it speaks at most once per interval.
type unknownHostWarning struct {
	mutex sync.Mutex
	last  time.Time
}

var unknownHostLog unknownHostWarning

func (w *unknownHostWarning) warn(host string) {
	w.mutex.Lock()
	defer w.mutex.Unlock()

	if !w.last.IsZero() && time.Since(w.last) < unknownHostLogInterval {
		return
	}
	w.last = time.Now()
	log.Warnf("authentication is disabled, but %q is not a known name of this device, so a login is required. "+
		"To open it without one, add the name to security.allowedHosts in %s and restart the server",
		host, config.ConfigurationFile)
}
