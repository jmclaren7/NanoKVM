package certificate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"NanoKVM-Server/utils"
)

const (
	deviceOrganization = "NanoKVM"
	// More than any device has, so that a misconfigured one cannot make a
	// certificate that clients refuse for its size.
	maxAddresses = 32
	// The longest common name X.509 allows.
	maxCommonName = 64
)

// The certificate is valid between fixed dates. The device has no clock that
// survives a power cut, so at the first start its own date may be 1970, and a
// certificate that starts "now" can be one that has already expired or, on a
// clock that is ahead, one that has not started for anybody.
//
// The start date matters on macOS and iOS: they refuse certificates issued
// since July 2019 that are valid for more than 825 days, and Chrome offers no
// way past that. A certificate that had to be replaced every two years would
// bring the browser's warning back each time.
var (
	validFrom  = time.Date(2019, time.January, 1, 0, 0, 0, 0, time.UTC)
	validUntil = time.Date(2049, time.December, 31, 0, 0, 0, 0, time.UTC)
)

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// pemPair is a pair in the form it is stored in.
type pemPair struct {
	crt []byte
	key []byte
}

func (p pemPair) parse() (*tls.Certificate, error) {
	pair, err := tls.X509KeyPair(p.crt, p.key)
	if err != nil {
		return nil, err
	}
	return &pair, nil
}

// deviceNames collects what the device can be reached by at this moment.
//
// The certificate is not replaced when one of these changes. A browser keeps the
// owner's exception for the certificate and the address together, so a new
// address asks once more either way, while a new certificate would also ask
// again at every address that has not changed, for example after each new DHCP
// lease. The owner can ask for a new one in the settings.
func deviceNames(local net.Addr) ([]string, []net.IP) {
	hostname, _ := os.Hostname()
	addresses, _ := net.InterfaceAddrs()
	// The address in use comes first, before the list is cut off.
	return certificateNames(hostname, append([]net.Addr{local}, addresses...))
}

func certificateNames(hostname string, addresses []net.Addr) ([]string, []net.IP) {
	names := []string{"localhost"}
	// The hostname is written as it is into the certificate, and one that is not
	// a host name makes it invalid.
	hostname = strings.ToLower(strings.TrimSuffix(hostname, "."))
	if labels := strings.Split(hostname, "."); !slices.ContainsFunc(labels, func(label string) bool {
		return !hostLabel.MatchString(label)
	}) && len(hostname) <= 253 && hostname != "localhost" {
		// mDNS announces the first label.
		for _, name := range []string{hostname, labels[0], labels[0] + ".local"} {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}

	ips := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	for _, address := range addresses {
		ip := addressIP(address)
		// A browser cannot open a link-local IPv6 address, which needs a zone.
		if ip == nil || ip.IsUnspecified() || (ip.To4() == nil && ip.IsLinkLocalUnicast()) {
			continue
		}
		if len(ips) < maxAddresses && !slices.ContainsFunc(ips, ip.Equal) {
			ips = append(ips, ip)
		}
	}
	return names, ips
}

func addressIP(address net.Addr) net.IP {
	switch value := address.(type) {
	case *net.IPNet:
		return value.IP
	case *net.TCPAddr:
		return value.IP
	default:
		return nil
	}
}

// makePair makes a self-signed certificate with a P-256 key, which every
// browser accepts and which this CPU handles many times faster than RSA.
func makePair(names []string, ips []net.IP) (pemPair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return pemPair{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return pemPair{}, err
	}

	commonName := deviceOrganization
	if len(names) > 1 && len(names[1]) <= maxCommonName {
		commonName = names[1]
	}
	template := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{deviceOrganization}, CommonName: commonName},
		NotBefore:             validFrom,
		NotAfter:              validUntil,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return pemPair{}, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return pemPair{}, err
	}
	return pemPair{
		crt: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		key: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}, nil
}

// store replaces the pair. A power cut between the two files leaves two that do
// not match, which the next start notices and repairs.
func (f Files) store(made pemPair) error {
	if err := f.keepForeign(); err != nil {
		return err
	}
	if err := writeFile(f.Key, made.key); err != nil {
		return err
	}
	return writeFile(f.Crt, made.crt)
}

// keepForeign moves files aside that the device did not make. An owner may have
// put a certificate here by hand, and the key may exist nowhere else.
func (f Files) keepForeign() error {
	if pair, err := tls.LoadX509KeyPair(f.Crt, f.Key); err == nil && MadeByDevice(pair.Leaf) {
		return nil
	}
	if err := utils.RestrictToOwner(f.Key); err != nil {
		return err
	}
	for _, path := range []string{f.Key, f.Crt} {
		if err := os.Rename(path, path+".bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// writeFile replaces the file in one step, readable by root only.
func writeFile(path string, data []byte) error {
	directory := filepath.Dir(path)
	// CreateTemp creates the file with mode 0600.
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()

	_, err = temporary.Write(data)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temporary.Name(), path); err != nil {
		return err
	}
	if dir, openErr := os.Open(directory); openErr == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}
