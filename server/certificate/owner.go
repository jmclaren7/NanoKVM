package certificate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const minRSABits = 2048

// StoreOwner checks the uploaded pair and stores it. The errors of the check
// are meant for the owner, and wrap ErrRefused.
func StoreOwner(crt, key string) error {
	data, err := checkOwner([]byte(crt), []byte(key), time.Now())
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return writeFile(Owner.Crt, data)
}

// RemoveOwner deletes the uploaded pair.
func RemoveOwner() error {
	if err := os.Remove(Owner.Crt); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ErrRefused marks an uploaded pair that cannot be used.
var ErrRefused = errors.New("certificate refused")

// checkOwner returns the pair as one file. It refuses what would leave the
// owner without a web interface: browsers let a user continue past an unknown
// issuer or a wrong name, but not past a key they cannot use.
func checkOwner(crt, key []byte, now time.Time) ([]byte, error) {
	if encrypted(key) {
		return nil, errors.New("the key is protected by a passphrase, remove it first")
	}
	pair, err := pemPair{crt: crt, key: key}.parse()
	if err != nil {
		return nil, err
	}
	leaf := pair.Leaf

	switch public := leaf.PublicKey.(type) {
	case *rsa.PublicKey:
		if public.N.BitLen() < minRSABits {
			return nil, fmt.Errorf("the RSA key has %d bits, browsers need at least %d", public.N.BitLen(), minRSABits)
		}
	case *ecdsa.PublicKey:
		if public.Curve != elliptic.P256() && public.Curve != elliptic.P384() {
			return nil, errors.New("browsers support only P-256 and P-384 for an ECDSA key")
		}
	default:
		return nil, errors.New("browsers support only RSA and ECDSA keys")
	}
	if leaf.KeyUsage != 0 && leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return nil, errors.New("the certificate does not allow digital signatures, which TLS needs")
	}
	if len(leaf.ExtKeyUsage)+len(leaf.UnknownExtKeyUsage) > 0 &&
		!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) &&
		!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) {
		return nil, errors.New("the certificate is not meant for a server")
	}
	if now.After(leaf.NotAfter) {
		return nil, fmt.Errorf("the certificate expired on %s", leaf.NotAfter.Format(time.DateOnly))
	}

	var data []byte
	for index, der := range pair.Certificate {
		if _, err = x509.ParseCertificate(der); err != nil {
			return nil, fmt.Errorf("certificate %d of the chain: %w", index+1, err)
		}
		data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		return nil, err
	}
	return append(data, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})...), nil
}

func encrypted(key []byte) bool {
	for {
		var block *pem.Block
		if block, key = pem.Decode(key); block == nil {
			return false
		}
		if block.Type == "ENCRYPTED PRIVATE KEY" || strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
			return true
		}
	}
}
