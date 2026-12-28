package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
	"github.com/mervick/aes-everywhere/go/aes256"
)

const testPassword = "valid-password"

// encryptedPassword encodes a password the way the web app sends it.
func encryptedPassword(password string) string {
	return url.QueryEscape(aes256.Encrypt(password, utils.SecretKey))
}

// TestAccountChangesThatEndShells lists which account changes end the shells an
// account left running, and what its open terminal page is told.
func TestAccountChangesThatEndShells(t *testing.T) {
	gin.SetMode(gin.TestMode)
	revoked := fmt.Sprintf("alice:%d", middleware.SessionRevokedCloseCode)
	refreshed := fmt.Sprintf("alice:%d", middleware.SessionRefreshedCloseCode)

	cases := []struct {
		name         string
		role         authn.Role
		permissions  []authn.Permission
		actor        string
		method, path string
		body         map[string]any
		want         []string
	}{
		{
			name: "disabled", role: authn.RoleUser, permissions: []authn.Permission{authn.PermTerminal},
			actor: "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"enabled": false}, want: []string{revoked},
		},
		{
			name: "deleted", role: authn.RoleUser, permissions: []authn.Permission{authn.PermTerminal},
			actor: "admin", method: http.MethodDelete, path: "/users/alice", want: []string{revoked},
		},
		{
			name: "terminal grant removed", role: authn.RoleUser,
			permissions: []authn.Permission{authn.PermTerminal, authn.PermPower},
			actor:       "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"permissions": []string{"power"}}, want: []string{refreshed},
		},
		{
			name: "demoted without the terminal grant", role: authn.RoleAdmin,
			actor: "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"role": "user", "permissions": []string{"power"}}, want: []string{refreshed},
		},
		{
			// The page may show another account's shell, which only an
			// administrator may use.
			name: "demoted with the terminal grant", role: authn.RoleAdmin,
			actor: "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"role": "user", "permissions": []string{"terminal"}}, want: []string{refreshed},
		},
		{
			name: "password reset by an administrator", role: authn.RoleUser,
			permissions: []authn.Permission{authn.PermTerminal},
			actor:       "admin", method: http.MethodPost, path: "/users/alice/password",
			body: map[string]any{"password": "another-password"}, want: []string{revoked},
		},
		{
			name: "own password change", role: authn.RoleUser, permissions: []authn.Permission{authn.PermTerminal},
			actor: "alice", method: http.MethodPost, path: "/password",
			body: map[string]any{"password": "another-password", "currentPassword": testPassword},
			want: []string{revoked},
		},
		{
			name: "logout", role: authn.RoleUser, permissions: []authn.Permission{authn.PermTerminal},
			actor: "alice", method: http.MethodPost, path: "/logout", want: []string{revoked},
		},
		{
			name: "unrelated grant removed", role: authn.RoleUser,
			permissions: []authn.Permission{authn.PermTerminal, authn.PermPower},
			actor:       "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"permissions": []string{"terminal"}},
		},
		{
			name: "promoted with the terminal grant", role: authn.RoleUser,
			permissions: []authn.Permission{authn.PermTerminal},
			actor:       "admin", method: http.MethodPut, path: "/users/alice",
			body: map[string]any{"role": "admin"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conf := config.GetInstance()
			originalConfig, originalStore := *conf, authn.DefaultStore
			originalCloser, originalUpdater := middleware.TerminalSessionCloser, systemPasswordUpdater
			t.Cleanup(func() {
				*conf = originalConfig
				authn.DefaultStore = originalStore
				middleware.TerminalSessionCloser = originalCloser
				systemPasswordUpdater = originalUpdater
			})
			systemPasswordUpdater = func(string) error {
				t.Error("changed the system password for an account that does not own the device")
				return nil
			}
			conf.Authentication = "enable"
			conf.JWT.RevokeTokensOnLogout = true
			authn.DefaultStore = authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
			if err := authn.DefaultStore.Create("alice", testPassword, tc.role, tc.permissions...); err != nil {
				t.Fatal(err)
			}
			var closed []string
			middleware.TerminalSessionCloser = func(username string, closeCode int) {
				closed = append(closed, fmt.Sprintf("%s:%d", username, closeCode))
			}

			for _, key := range []string{"password", "currentPassword"} {
				if password, ok := tc.body[key].(string); ok {
					tc.body[key] = encryptedPassword(password)
				}
			}
			body, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			router.Use(func(c *gin.Context) {
				user, err := authn.DefaultStore.Get(tc.actor)
				if err != nil {
					t.Errorf("load %s: %v", tc.actor, err)
					c.Abort()
					return
				}
				c.Set("principal", middleware.Principal{Username: user.Username, Role: user.Role})
			})
			service := NewService()
			router.PUT("/users/:username", service.UpdateUser)
			router.DELETE("/users/:username", service.DeleteUser)
			router.POST("/users/:username/password", service.ChangeUserPassword)
			router.POST("/password", service.ChangePassword)
			router.POST("/logout", service.Logout)

			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(string(body)))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"code":0`) {
				t.Fatalf("request failed: status %d, %s", response.Code, response.Body.String())
			}
			if !slices.Equal(closed, tc.want) {
				t.Fatalf("shells closed for %v, want %v", closed, tc.want)
			}
		})
	}
}
