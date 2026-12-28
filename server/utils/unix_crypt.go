package utils

import (
	"bytes"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"errors"
	"hash"
	"strconv"
	"strings"
)

// ErrUnknownCryptScheme is returned for a password field this package cannot
// check, such as a DES or yescrypt hash.
var ErrUnknownCryptScheme = errors.New("unknown password hash scheme")

const (
	cryptAlphabet = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

	shaCryptDefaultRounds = 5000
	shaCryptMinRounds     = 1000
	// Far above what the base system's tools write. The device's CPU could be
	// kept busy for minutes by a higher count.
	shaCryptMaxRounds = 200_000
)

// The order in which each scheme encodes the bytes of its digest, three at a
// time. A group with fewer bytes is the last one.
var (
	md5CryptOrder = [][]int{
		{0, 6, 12}, {1, 7, 13}, {2, 8, 14}, {3, 9, 15}, {4, 10, 5}, {11},
	}
	sha256CryptOrder = [][]int{
		{0, 10, 20}, {21, 1, 11}, {12, 22, 2}, {3, 13, 23}, {24, 4, 14},
		{15, 25, 5}, {6, 16, 26}, {27, 7, 17}, {18, 28, 8}, {9, 19, 29}, {31, 30},
	}
	sha512CryptOrder = [][]int{
		{0, 21, 42}, {22, 43, 1}, {44, 2, 23}, {3, 24, 45}, {25, 46, 4},
		{47, 5, 26}, {6, 27, 48}, {28, 49, 7}, {50, 8, 29}, {9, 30, 51},
		{31, 52, 10}, {53, 11, 32}, {12, 33, 54}, {34, 55, 13}, {56, 14, 35},
		{15, 36, 57}, {37, 58, 16}, {59, 17, 38}, {18, 39, 60}, {40, 61, 19},
		{62, 20, 41}, {63},
	}
)

// UnixPasswordMatches reports whether password is the one behind field, the
// second field of a line in /etc/shadow. It knows the schemes the base system
// and its passwd write: MD5 ($1$), SHA-256 ($5$) and SHA-512 ($6$). An empty
// field lets everyone in, so it matches any password. A locked one matches none.
func UnixPasswordMatches(field, password string) (bool, error) {
	if field == "" {
		return true, nil
	}
	if strings.HasPrefix(field, "!") || strings.HasPrefix(field, "*") {
		return false, nil
	}

	parts := strings.Split(field, "$")
	if len(parts) < 4 || parts[0] != "" {
		return false, ErrUnknownCryptScheme
	}
	key := []byte(password)

	if parts[1] == "1" && len(parts) == 4 {
		return equalDigest(parts[3], md5Crypt(key, clampSalt(parts[2], 8))), nil
	}

	var newHash func() hash.Hash
	var order [][]int
	switch parts[1] {
	case "5":
		newHash, order = sha256.New, sha256CryptOrder
	case "6":
		newHash, order = sha512.New, sha512CryptOrder
	default:
		return false, ErrUnknownCryptScheme
	}

	rounds := shaCryptDefaultRounds
	rest := parts[2:]
	if value, ok := strings.CutPrefix(rest[0], "rounds="); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed > shaCryptMaxRounds {
			return false, ErrUnknownCryptScheme
		}
		rounds = max(parsed, shaCryptMinRounds)
		rest = rest[1:]
	}
	if len(rest) != 2 {
		return false, ErrUnknownCryptScheme
	}
	return equalDigest(rest[1], shaCrypt(newHash, order, key, clampSalt(rest[0], 16), rounds)), nil
}

func equalDigest(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func clampSalt(salt string, limit int) []byte {
	return []byte(salt[:min(len(salt), limit)])
}

// repeatTo repeats block until it is length bytes long.
func repeatTo(block []byte, length int) []byte {
	return bytes.Repeat(block, length/len(block)+1)[:length]
}

func sum(newHash func() hash.Hash, chunks ...[]byte) []byte {
	h := newHash()
	for _, chunk := range chunks {
		h.Write(chunk)
	}
	return h.Sum(nil)
}

func encodeCrypt(digest []byte, order [][]int) string {
	var out strings.Builder
	for _, group := range order {
		value, characters := 0, len(group)+1
		for _, index := range group {
			value = value<<8 | int(digest[index])
		}
		for ; characters > 0; characters-- {
			out.WriteByte(cryptAlphabet[value&0x3f])
			value >>= 6
		}
	}
	return out.String()
}

func md5Crypt(key, salt []byte) string {
	digest := sum(md5.New, key, salt, key)

	h := md5.New()
	h.Write(key)
	h.Write([]byte("$1$"))
	h.Write(salt)
	h.Write(repeatTo(digest, len(key)))
	for n := len(key); n > 0; n >>= 1 {
		if n&1 != 0 {
			h.Write([]byte{0})
		} else {
			h.Write(key[:1])
		}
	}
	digest = h.Sum(nil)

	for round := 0; round < 1000; round++ {
		digest = cryptRound(md5.New, round, digest, key, salt)
	}
	return encodeCrypt(digest, md5CryptOrder)
}

func shaCrypt(newHash func() hash.Hash, order [][]int, key, salt []byte, rounds int) string {
	digest := sum(newHash, key, salt, key)

	h := newHash()
	h.Write(key)
	h.Write(salt)
	h.Write(repeatTo(digest, len(key)))
	for n := len(key); n > 0; n >>= 1 {
		if n&1 != 0 {
			h.Write(digest)
		} else {
			h.Write(key)
		}
	}
	digest = h.Sum(nil)

	p := repeatTo(sum(newHash, bytes.Repeat(key, len(key))), len(key))
	s := repeatTo(sum(newHash, bytes.Repeat(salt, 16+int(digest[0]))), len(salt))

	for round := 0; round < rounds; round++ {
		digest = cryptRound(newHash, round, digest, p, s)
	}
	return encodeCrypt(digest, order)
}

// cryptRound is the step both families repeat.
func cryptRound(newHash func() hash.Hash, round int, digest, key, salt []byte) []byte {
	h := newHash()
	if round&1 != 0 {
		h.Write(key)
	} else {
		h.Write(digest)
	}
	if round%3 != 0 {
		h.Write(salt)
	}
	if round%7 != 0 {
		h.Write(key)
	}
	if round&1 != 0 {
		h.Write(digest)
	} else {
		h.Write(key)
	}
	return h.Sum(nil)
}
