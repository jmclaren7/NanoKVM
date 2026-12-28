package network

import (
	"crypto/subtle"
	"net"
	"net/http"
	"sync"
	"time"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	wifiInterface = "wlan0"

	// Setup is locked after this many wrong keys, over all clients, until
	// setup mode is started again and generates a new key.
	maxSetupFailures = 10
	setupErrorDelay  = 2 * time.Second
)

// setupAccess guards the setup endpoints. They need no login, only the key that
// the OLED shows while the setup access point is on.
type setupAccess struct {
	inSetupMode func() bool
	key         func() string
	interfaces  func() (map[string][]net.Addr, error)
	errorDelay  time.Duration

	mu        sync.Mutex
	failedKey string
	failures  int
}

func newSetupAccess() *setupAccess {
	return &setupAccess{
		inSetupMode: func() bool { return isSupported() && isAPMode() },
		key:         getApPassword,
		interfaces:  interfaceAddresses,
		errorDelay:  setupErrorDelay,
	}
}

// OnSetupAccessPoint reports whether the request comes from a client on the
// setup access point.
func OnSetupAccessPoint(r *http.Request) bool {
	access := newSetupAccess()
	return access.inSetupMode() && access.fromSetupNetwork(r)
}

// authorize reports whether the request may use the setup endpoints. If not, it
// has already sent the response.
func (a *setupAccess) authorize(c *gin.Context) bool {
	var rsp proto.Response

	if !a.inSetupMode() || !a.fromSetupNetwork(c.Request) {
		time.Sleep(a.errorDelay)
		rsp.ErrRsp(c, -1, "invalid mode")
		return false
	}

	valid, locked := a.checkKey(c.GetHeader("X-AP-Key"))
	if locked {
		time.Sleep(a.errorDelay)
		rsp.ErrRsp(c, -5, "too many failed attempts")
		return false
	}
	if !valid {
		time.Sleep(a.errorDelay)
		rsp.ErrRsp(c, -4, "unauthorized")
		return false
	}

	return true
}

// checkKey counts a failure before it returns, so requests in parallel cannot
// get more attempts than requests in sequence.
func (a *setupAccess) checkKey(given string) (valid bool, locked bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	expected := a.key()
	if expected == "" {
		// Unreadable is not a new key: the count must not start over.
		return false, false
	}
	if expected != a.failedKey {
		a.failedKey = expected
		a.failures = 0
	}

	if a.failures >= maxSetupFailures {
		return false, true
	}

	if subtle.ConstantTimeCompare([]byte(given), []byte(expected)) != 1 {
		a.failures++
		if a.failures == maxSetupFailures {
			log.Warnf("wifi setup locked after %d wrong keys", a.failures)
		}
		return false, false
	}

	return true, false
}

// fromSetupNetwork reports whether the client is on the setup access point.
//
// The local address alone does not tell: Linux accepts packets for the address
// of wlan0 on every interface, so a client on the wired network can reach it
// with a static route. The client's address has to be in the subnet of wlan0 as
// well. Replies to it then leave through wlan0, so a client elsewhere that forges
// such an address never completes a connection.
func (a *setupAccess) fromSetupNetwork(r *http.Request) bool {
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	localIP := addrIPv4(local)
	remoteIP := parseIPv4(r.RemoteAddr)
	if localIP == nil || remoteIP == nil {
		return false
	}

	interfaces, err := a.interfaces()
	if err != nil {
		log.Errorf("failed to list network interfaces: %s", err)
		return false
	}

	// Replies take the route with the longest prefix. On a tie they may leave
	// through the other interface.
	setupPrefix, otherPrefix := -1, -1
	for name, addresses := range interfaces {
		for _, address := range addresses {
			network, ok := address.(*net.IPNet)
			if !ok || !network.Contains(remoteIP) {
				continue
			}
			prefix, _ := network.Mask.Size()
			if name != wifiInterface {
				otherPrefix = max(otherPrefix, prefix)
			} else if network.IP.Equal(localIP) {
				setupPrefix = max(setupPrefix, prefix)
			}
		}
	}

	return setupPrefix > otherPrefix
}

// The access point has an IPv4 address only.
func addrIPv4(address net.Addr) net.IP {
	if address == nil {
		return nil
	}

	return parseIPv4(address.String())
}

func parseIPv4(hostPort string) net.IP {
	host, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		return nil
	}

	return net.ParseIP(host).To4()
}

func interfaceAddresses() (map[string][]net.Addr, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	addresses := make(map[string][]net.Addr, len(interfaces))
	for _, iface := range interfaces {
		if addresses[iface.Name], err = iface.Addrs(); err != nil {
			return nil, err
		}
	}

	return addresses, nil
}
