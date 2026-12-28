package certificate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func filesIn(directory, name string) Files {
	return Files{Crt: filepath.Join(directory, name+".crt"), Key: filepath.Join(directory, name+".key")}
}

// foreign makes a pair the way an owner or an earlier release would.
func foreign(t *testing.T, change func(*x509.Certificate)) pemPair {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return sign(t, key, key.Public(), change)
}

func sign(t *testing.T, key, public any, change func(*x509.Certificate)) pemPair {
	t.Helper()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "kvm.example.com"},
		DNSNames:     []string{"kvm.example.com"},
		NotBefore:    time.Now().Add(-48 * time.Hour),
		NotAfter:     time.Now().Add(48 * time.Hour),
	}
	if change != nil {
		change(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pemPair{
		crt: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		key: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}
}

// earlierRelease changes a template into what GenerateCert used to make.
func earlierRelease(template *x509.Certificate) {
	template.Subject = pkix.Name{CommonName: "localhost"}
	template.DNSNames = []string{"localhost"}
	template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
}

func expired(template *x509.Certificate) {
	template.NotBefore, template.NotAfter = time.Unix(0, 0), time.Unix(0, 0).AddDate(10, 0, 0)
}

func write(t *testing.T, files Files, pair pemPair) {
	t.Helper()
	for path, data := range map[string][]byte{files.Crt: pair.crt, files.Key: pair.key} {
		if data == nil {
			continue
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func leafOf(t *testing.T, pair pemPair) *x509.Certificate {
	t.Helper()
	parsed, err := pair.parse()
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Leaf
}

// connect does a real handshake with the source and returns its certificate.
func connect(t *testing.T, source *Source, client *tls.Config) *x509.Certificate {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: source.Get})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		if conn, err := listener.Accept(); err == nil {
			_ = conn.(*tls.Conn).Handshake()
			_ = conn.Close()
		}
	}()
	conn, err := tls.Dial("tcp", listener.Addr().String(), client)
	if err != nil {
		t.Fatalf("handshake: %s", err)
	}
	defer conn.Close()
	return conn.ConnectionState().PeerCertificates[0]
}

func untrusting() *tls.Config { return &tls.Config{InsecureSkipVerify: true} }

func TestNewDeviceMakesOneCertificateAndKeepsIt(t *testing.T) {
	device := filesIn(t.TempDir(), "server")

	first := connect(t, open(device, device), untrusting())
	again := open(device, device)
	if again.Leaf() == nil || !again.Leaf().Equal(first) {
		t.Fatal("the certificate changed with a restart")
	}
	if !connect(t, again, untrusting()).Equal(first) {
		t.Fatal("another certificate is served after a restart")
	}
	for _, path := range []string{device.Key, device.Crt} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v, %v, want mode 600", path, info, err)
		}
	}

	// A client that was given the certificate accepts it for the device.
	pool := x509.NewCertPool()
	pool.AddCert(first)
	names := []string{"localhost", "127.0.0.1", "::1"}
	if hostname, _ := os.Hostname(); hostLabel.MatchString(hostname) && hostname != "localhost" {
		names = append(names, hostname, hostname+".local")
	}
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		for _, name := range names {
			connect(t, again, &tls.Config{RootCAs: pool, ServerName: name, MinVersion: version, MaxVersion: version})
		}
	}
}

func TestCertificateIsValidOnAnyClockAndOnMacOS(t *testing.T) {
	made, err := makePair(certificateNames("kvm-1234", nil))
	if err != nil {
		t.Fatal(err)
	}
	leaf := leafOf(t, made)
	// The rule about 825 days applies to certificates issued after this date.
	if !leaf.NotBefore.Before(time.Date(2019, time.July, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("NotBefore = %s", leaf.NotBefore)
	}
	if leaf.NotAfter.Before(time.Now().AddDate(15, 0, 0)) {
		t.Fatalf("NotAfter = %s", leaf.NotAfter)
	}
	if !MadeByDevice(leaf) || leaf.Subject.CommonName != "kvm-1234" {
		t.Fatalf("subject = %s", leaf.Subject)
	}
}

func TestParallelClientsGetTheSameCertificate(t *testing.T) {
	device := filesIn(t.TempDir(), "server")
	source := open(device, device)
	leaves := make([]*x509.Certificate, 8)
	var group sync.WaitGroup
	for index := range leaves {
		group.Add(1)
		go func() {
			defer group.Done()
			if pair, err := source.Get(nil); err == nil {
				leaves[index] = pair.Leaf
			}
		}()
	}
	group.Wait()
	for _, leaf := range leaves {
		if leaf == nil || !leaf.Equal(leaves[0]) {
			t.Fatal("clients got different certificates")
		}
	}
}

func TestCertificateNames(t *testing.T) {
	addresses := []net.Addr{
		nil,
		&net.TCPAddr{IP: net.ParseIP("10.0.0.5"), Port: 443},
		&net.IPNet{IP: net.ParseIP("192.168.1.20")},
		&net.IPNet{IP: net.ParseIP("127.0.0.1")},
		&net.IPNet{IP: net.ParseIP("10.0.0.5")},
		&net.IPNet{IP: net.ParseIP("fe80::1")},
		&net.IPNet{IP: net.ParseIP("2001:db8::1")},
	}
	tests := []struct {
		hostname string
		want     []string
	}{
		{"kvm-1234", []string{"localhost", "kvm-1234", "kvm-1234.local"}},
		{"KVM.lan.", []string{"localhost", "kvm.lan", "kvm", "kvm.local"}},
		{"localhost", []string{"localhost"}},
		{"", []string{"localhost"}},
		{"(none)", []string{"localhost"}},
		// Earlier releases accepted any text as a hostname.
		{"my kvm", []string{"localhost"}},
		{"küche", []string{"localhost"}},
		{strings.Repeat("a", 64), []string{"localhost"}},
	}
	for _, test := range tests {
		names, ips := certificateNames(test.hostname, addresses)
		if !slices.Equal(names, test.want) {
			t.Errorf("%q: names = %q, want %q", test.hostname, names, test.want)
		}
		var got []string
		for _, ip := range ips {
			got = append(got, ip.String())
		}
		if want := []string{"127.0.0.1", "::1", "10.0.0.5", "192.168.1.20", "2001:db8::1"}; !slices.Equal(got, want) {
			t.Errorf("addresses = %q, want %q", got, want)
		}
		made, err := makePair(names, ips)
		if err != nil {
			t.Fatalf("%q: %s", test.hostname, err)
		}
		if leaf := leafOf(t, made); !slices.Equal(leaf.DNSNames, names) || len(leaf.IPAddresses) != len(ips) {
			t.Fatalf("certificate names %v %v", leaf.DNSNames, leaf.IPAddresses)
		}
	}
}

func TestWebInterfaceSurvivesUnusableCertificates(t *testing.T) {
	good, other := foreign(t, nil), foreign(t, nil)
	tests := []struct {
		name string
		pair pemPair
	}{
		{"certificate missing", pemPair{key: good.key}},
		{"key missing", pemPair{crt: good.crt}},
		{"empty files", pemPair{crt: []byte{}, key: []byte{}}},
		{"cut off", pemPair{crt: good.crt[:len(good.crt)/2], key: good.key}},
		{"key of another certificate", pemPair{crt: good.crt, key: other.key}},
	}
	for _, test := range tests {
		for _, place := range []string{"server", "custom"} {
			t.Run(test.name+", "+place, func(t *testing.T) {
				directory := t.TempDir()
				device, configured := filesIn(directory, "server"), filesIn(directory, place)
				write(t, configured, test.pair)

				leaf := connect(t, open(configured, device), untrusting())
				if !MadeByDevice(leaf) {
					t.Fatalf("unexpected certificate %s", leaf.Subject)
				}
				if reopened := open(configured, device).Leaf(); reopened == nil || !reopened.Equal(leaf) {
					t.Fatal("the replacement changed with a restart")
				}
				// The key of an owner may exist nowhere else.
				kept := configured
				if place == "server" {
					kept = Files{Crt: device.Crt + ".bak", Key: device.Key + ".bak"}
					if info, err := os.Stat(kept.Key); err == nil && info.Mode().Perm() != 0o600 {
						t.Errorf("mode of the kept key = %o", info.Mode().Perm())
					}
				}
				for path, want := range map[string][]byte{kept.Crt: test.pair.crt, kept.Key: test.pair.key} {
					if got, _ := os.ReadFile(path); string(got) != string(want) {
						t.Errorf("%s was lost", path)
					}
				}
			})
		}
	}
}

func TestDevicePairReplacesAnUnusableOwnerPair(t *testing.T) {
	directory := t.TempDir()
	device, configured := filesIn(directory, "server"), filesIn(directory, "custom")
	made := foreign(t, earlierRelease)
	write(t, device, made)
	if leaf := open(configured, device).Leaf(); leaf == nil || !leaf.Equal(leafOf(t, made)) {
		t.Fatal("the existing certificate of the device is not used")
	}
}

func TestExpiredCertificates(t *testing.T) {
	directory := t.TempDir()
	device, configured := filesIn(directory, "server"), filesIn(directory, "custom")

	// The browser lets the owner past the date, so nothing is gained by
	// replacing it.
	own := foreign(t, expired)
	write(t, configured, own)
	if leaf := open(configured, device).Leaf(); leaf == nil || !leaf.Equal(leafOf(t, own)) {
		t.Fatal("an expired certificate of the owner is not used")
	}

	write(t, device, foreign(t, func(template *x509.Certificate) { earlierRelease(template); expired(template) }))
	leaf := connect(t, open(device, device), untrusting())
	if time.Now().After(leaf.NotAfter) || !MadeByDevice(leaf) {
		t.Fatalf("an expired certificate of the device is still used until %s", leaf.NotAfter)
	}
}

func TestCertificateWorksWithoutAWritableDirectory(t *testing.T) {
	device := filesIn(filepath.Join(t.TempDir(), "missing"), "server")
	source := open(device, device)
	first := connect(t, source, untrusting())
	if !connect(t, source, untrusting()).Equal(first) {
		t.Fatal("the certificate changes with every client")
	}
}

func TestTurningHTTPSOnKeepsAUsableCertificate(t *testing.T) {
	local := &net.TCPAddr{IP: net.ParseIP("192.0.2.7"), Port: 80}
	load := func(files Files) *x509.Certificate {
		t.Helper()
		pair, err := files.load()
		if err != nil {
			t.Fatal(err)
		}
		return pair.Leaf
	}

	directory := t.TempDir()
	device, custom := filesIn(directory, "server"), filesIn(directory, "custom")

	// Nothing there yet, also with the relative default of earlier releases.
	for _, configured := range []Files{device, {Crt: "server.crt", Key: "server.key"}} {
		files, err := forEnabling(configured, device, local)
		if err != nil || files != device {
			t.Fatalf("got %v, %v", files, err)
		}
	}
	made := load(device)
	if !slices.ContainsFunc(made.IPAddresses, local.IP.Equal) {
		t.Fatalf("the address in use is missing in %v", made.IPAddresses)
	}

	// Off and on again.
	if _, err := forEnabling(device, device, local); err != nil || !load(device).Equal(made) {
		t.Fatalf("the certificate changed: %v", err)
	}
	write(t, custom, foreign(t, nil))
	if files, err := forEnabling(custom, device, local); err != nil || files != custom {
		t.Fatalf("the owner's certificate is not kept: %v, %v", files, err)
	}

	// Earlier releases made a new one each time, and theirs names no device.
	write(t, device, foreign(t, earlierRelease))
	files, err := forEnabling(device, device, local)
	if err != nil || files != device || !slices.ContainsFunc(load(device).IPAddresses, local.IP.Equal) {
		t.Fatalf("got %v, %v, %v", files, err, load(device).IPAddresses)
	}
	if _, err = os.Stat(device.Key + ".bak"); err == nil {
		t.Fatal("a certificate of the device was kept as if it were the owner's")
	}
}

func TestOwnerCertificateChecks(t *testing.T) {
	now := time.Now()
	good, other := foreign(t, nil), foreign(t, nil)
	intermediate := foreign(t, func(template *x509.Certificate) { template.Subject.CommonName = "intermediate" })
	rsaKey := func(bits int) *rsa.PrivateKey {
		key, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	strong, weak := rsaKey(2048), rsaKey(1024)
	p521, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encryptedKey := []byte("-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,00\n\nAAAA\n-----END RSA PRIVATE KEY-----\n")
	damaged := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")})

	tests := []struct {
		name string
		pair pemPair
		want string // part of the message, empty if accepted
	}{
		{"ECDSA", good, ""},
		{"RSA", sign(t, strong, strong.Public(), nil), ""},
		{"with its chain", pemPair{crt: slices.Concat(good.crt, intermediate.crt), key: good.key}, ""},
		{"text around it", pemPair{crt: slices.Concat([]byte("subject=kvm\n"), good.crt), key: slices.Concat(good.key, []byte("\n\n"))}, ""},
		{"not valid yet", foreign(t, func(c *x509.Certificate) { c.NotBefore = now.AddDate(0, 0, 1) }), ""},
		{"for TLS servers", foreign(t, func(c *x509.Certificate) {
			c.KeyUsage, c.ExtKeyUsage = x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}), ""},

		{"nothing", pemPair{}, "PEM"},
		{"chain in the wrong order", pemPair{crt: slices.Concat(intermediate.crt, good.crt), key: good.key}, "does not match"},
		{"another key", pemPair{crt: good.crt, key: other.key}, "does not match"},
		{"certificate in place of the key", pemPair{crt: good.crt, key: good.crt}, "key"},
		{"damaged chain", pemPair{crt: slices.Concat(good.crt, damaged), key: good.key}, "certificate 2"},
		{"encrypted key", pemPair{crt: good.crt, key: encryptedKey}, "passphrase"},
		{"encrypted PKCS #8 key", pemPair{crt: good.crt, key: pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte("x")})}, "passphrase"},
		{"expired", foreign(t, expired), "expired"},
		{"small RSA key", sign(t, weak, weak.Public(), nil), "1024 bits"},
		{"curve that browsers lack", sign(t, p521, p521.Public(), nil), "P-256"},
		{"for clients only", foreign(t, func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth} }), "server"},
		{"no signatures", foreign(t, func(c *x509.Certificate) { c.KeyUsage = x509.KeyUsageKeyEncipherment }), "signatures"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data, err := checkOwner(test.pair.crt, test.pair.key, now)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("error = %v, want one about %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "custom.pem")
			if err = writeFile(path, data); err != nil {
				t.Fatal(err)
			}
			source := open(Files{Crt: path, Key: path}, filesIn(t.TempDir(), "server"))
			if !connect(t, source, untrusting()).Equal(leafOf(t, test.pair)) {
				t.Fatal("another certificate is served")
			}
		})
	}
}
