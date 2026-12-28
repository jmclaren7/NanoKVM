package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"

	"NanoKVM-Server/authn"

	"github.com/gin-gonic/gin"
)

// A browser that has logged in to an account keeps a cookie that proves it. Its
// next logins to that account are counted by themselves, so that nobody can
// lock the owner out by failing to log in, not even from behind the same proxy
// or router. The cookie does not replace the password, and a browser that has
// it is locked out by its own failures like any other source.
//
// The cookie is signed with the stored password hash. It therefore survives a
// restart, needs no storage, and ends with the next password change.
//
// Over plain HTTP it has a second name, for the same reason as the session
// cookie: see middleware.PlainCookieName.
const (
	knownClientCookie   = "nano-kvm-known-client"
	plainKnownClient    = knownClientCookie + "-http"
	knownClientPath     = "/api/auth/login"
	knownClientLifetime = 365 * 24 * 60 * 60 // seconds
	knownClientIDSize   = 16
)

func knownClientSignature(username, passwordHash string, id []byte) []byte {
	mac := hmac.New(sha256.New, []byte(passwordHash))
	mac.Write([]byte("known client\x00" + username + "\x00"))
	mac.Write(id)
	return mac.Sum(nil)
}

func setKnownClientCookie(c *gin.Context, user *authn.User) {
	id := make([]byte, knownClientIDSize)
	_, _ = rand.Read(id) // never returns an error
	value := base64.RawURLEncoding.EncodeToString(id) + "." +
		base64.RawURLEncoding.EncodeToString(knownClientSignature(user.Username, user.PasswordHash, id))
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(knownClientCookie, value, knownClientLifetime, knownClientPath, "", isSecureContext(c), true)
	if !isSecureContext(c) {
		c.SetCookie(plainKnownClient, value, knownClientLifetime, knownClientPath, "", false, true)
	}
}

// knownClient returns the source that this browser's logins to the account
// count against, or false if it has not logged in to it before.
func knownClient(c *gin.Context, username string) (string, bool) {
	value, err := c.Cookie(knownClientCookie)
	if err != nil {
		value, err = c.Cookie(plainKnownClient)
	}
	if err != nil {
		return "", false
	}
	encodedID, encodedSignature, _ := strings.Cut(value, ".")
	id, idErr := base64.RawURLEncoding.DecodeString(encodedID)
	signature, signatureErr := base64.RawURLEncoding.DecodeString(encodedSignature)
	if idErr != nil || signatureErr != nil || len(id) != knownClientIDSize {
		return "", false
	}
	// An unknown account takes the same steps, so that the time does not tell.
	passwordHash := ""
	if user, getErr := authn.DefaultStore.Get(username); getErr == nil {
		passwordHash = user.PasswordHash
	}
	if !hmac.Equal(signature, knownClientSignature(username, passwordHash, id)) || passwordHash == "" {
		return "", false
	}
	return "known client " + base64.RawURLEncoding.EncodeToString(id), true
}
