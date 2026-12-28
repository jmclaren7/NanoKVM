package auth

import (
	"net/http"
	"path/filepath"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
)

func TestLogoutRevokesWhateverAnOldConfigurationSays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	if _, err := store.SetPassword("admin", "admin-password"); err != nil {
		t.Fatal(err)
	}
	defer useTestStore(store)()
	config.GetInstance().JWT.RevokeTokensOnLogout = false

	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	authenticated := router.Group("/").Use(middleware.CheckToken())
	authenticated.GET("/account", service.GetAccount)
	authenticated.POST("/logout", service.Logout)

	cookie := loginCookie(t, router, "admin", "admin-password")
	if code := requestJSON(router, http.MethodPost, "/logout", nil, cookie); code != http.StatusOK {
		t.Fatalf("logout status = %d", code)
	}
	if code := requestJSON(router, http.MethodGet, "/account", nil, cookie); code != http.StatusUnauthorized {
		t.Fatalf("copied cookie still works after logout: status = %d", code)
	}
}
