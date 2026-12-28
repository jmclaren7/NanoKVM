// Package certificate provides the certificate of the HTTPS listener: the one
// the device makes for itself, or one the owner supplied.
package certificate

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// Files names the certificate and the key of a pair. One file may hold both.
type Files struct {
	Crt string
	Key string
}

var (
	// Device is the pair the device makes. Earlier releases used the same files.
	Device = Files{Crt: "/etc/kvm/server.crt", Key: "/etc/kvm/server.key"}
	// Owner is the uploaded pair with its chain. One file for both means that
	// replacing it is one step.
	Owner = Files{Crt: "/etc/kvm/custom.pem", Key: "/etc/kvm/custom.pem"}
)

// Source hands out the certificate of a listener. It always has one: a device
// that is far away must not lose its web interface over a certificate file.
type Source struct {
	device Files

	mutex sync.Mutex
	pair  *tls.Certificate
}

// Open loads the configured pair. If it cannot be used, the device's own pair
// takes its place, and if there is none, one is made for the first client: by
// then the network is up, so the certificate can name the device's addresses.
func Open(configured Files) *Source {
	return open(configured, Device)
}

func open(configured, device Files) *Source {
	source := &Source{device: device}
	pair, err := configured.load()
	if err == nil {
		source.pair = pair
		return source
	}
	if configured != device {
		log.Errorf("the HTTPS certificate %s cannot be used: %s. Using the device's own one instead", configured.Crt, err)
		if pair, err = device.load(); err == nil {
			source.pair = pair
			return source
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		log.Info("there is no HTTPS certificate yet, one is made for the first client")
	} else {
		log.Errorf("the HTTPS certificate %s cannot be used: %s. A new one is made for the first client", device.Crt, err)
	}
	return source
}

// Get is a tls.Config.GetCertificate function.
func (s *Source) Get(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.pair != nil {
		return s.pair, nil
	}
	var local net.Addr
	if hello != nil && hello.Conn != nil {
		local = hello.Conn.LocalAddr()
	}
	made, err := makePair(deviceNames(local))
	if err != nil {
		log.Errorf("failed to make an HTTPS certificate: %s", err)
		return nil, err
	}
	pair, err := made.parse()
	if err != nil {
		return nil, err
	}
	if err = s.device.store(made); err != nil {
		log.Errorf("failed to store the HTTPS certificate, so it changes with the next start: %s", err)
	} else {
		log.Infof("made an HTTPS certificate for %v %v", pair.Leaf.DNSNames, pair.Leaf.IPAddresses)
	}
	s.pair = pair
	return pair, nil
}

// Leaf returns the certificate in use, or nil before the first client.
func (s *Source) Leaf() *x509.Certificate {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.pair == nil {
		return nil
	}
	return s.pair.Leaf
}

// ForEnabling returns the pair to turn HTTPS on with: the configured one, the
// device's own one, or a new one.
func ForEnabling(configured Files, local net.Addr) (Files, error) {
	return forEnabling(configured, Device, local)
}

func forEnabling(configured, device Files, local net.Addr) (Files, error) {
	for _, files := range []Files{configured, device} {
		// Earlier releases made a new certificate each time, so nobody can
		// count on one of theirs while HTTPS is off, and it does not name the
		// device.
		if pair, err := files.load(); err == nil && !madeByEarlierRelease(pair.Leaf) {
			return files, nil
		}
	}
	return device, renew(device, local)
}

// Renew replaces the device's own pair with one for its current names and
// addresses.
func Renew(local net.Addr) error {
	return renew(Device, local)
}

func renew(device Files, local net.Addr) error {
	made, err := makePair(deviceNames(local))
	if err != nil {
		return err
	}
	return device.store(made)
}

// load reads the pair. An expired one is still used: the browser says so and
// lets the owner continue, and the clock of the device may be the one that is
// wrong. Only a certificate of an earlier release is given up then, because the
// device can make a new one by itself. Some of those were made before the clock
// was set and ended in 1980.
func (f Files) load() (*tls.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(f.Crt, f.Key)
	if err != nil {
		return nil, err
	}
	if time.Now().After(pair.Leaf.NotAfter) {
		expired := fmt.Errorf("it expired on %s", pair.Leaf.NotAfter.Format(time.DateOnly))
		if madeByEarlierRelease(pair.Leaf) {
			return nil, expired
		}
		log.Warnf("the HTTPS certificate %s is used, but %s", f.Crt, expired)
	}
	return &pair, nil
}

// MadeByDevice reports whether the device made the certificate, in this or in
// an earlier release.
func MadeByDevice(leaf *x509.Certificate) bool {
	if madeByEarlierRelease(leaf) {
		return true
	}
	organization := leaf.Subject.Organization
	return bytes.Equal(leaf.RawIssuer, leaf.RawSubject) &&
		len(organization) == 1 && organization[0] == deviceOrganization
}

// madeByEarlierRelease recognises certificates that name no device at all.
func madeByEarlierRelease(leaf *x509.Certificate) bool {
	if leaf.Subject.String() != "CN=localhost" || leaf.Issuer.String() != "CN=localhost" ||
		len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != "localhost" {
		return false
	}
	for _, address := range leaf.IPAddresses {
		if !address.IsLoopback() {
			return false
		}
	}
	return true
}

// Fingerprint returns the SHA-256 fingerprint the way browsers show it.
func Fingerprint(leaf *x509.Certificate) string {
	sum := sha256.Sum256(leaf.Raw)
	return fmt.Sprintf("% X", sum[:])
}
