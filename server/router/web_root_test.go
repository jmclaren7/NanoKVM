package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// web serves the directory "web" next to the program, here the test binary.
func createWebRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(filepath.Dir(program), "web")
	if err = os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })

	for name, content := range files {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filename, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestWebServesFilesButListsNoDirectory(t *testing.T) {
	root := createWebRoot(t, map[string]string{
		"index.html":           "the app",
		"sipeed.ico":           "the logo",
		"assets/index-abc1.js": "the script",
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	web(r)

	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://device"+path, nil))
		return recorder
	}

	for _, tt := range []struct {
		path, body, cacheControl string
	}{
		{"/", "the app", "no-cache"},
		{"//", "the app", "no-cache"},
		{"/?lang=en", "the app", "no-cache"},
		{"/sipeed.ico", "the logo", ""},
		{"/assets/index-abc1.js", "the script", "public, max-age=31536000, immutable"},
	} {
		got := get(tt.path)
		if got.Code != http.StatusOK || got.Body.String() != tt.body {
			t.Errorf("%s = %d %q, want 200 %q", tt.path, got.Code, got.Body.String(), tt.body)
		}
		if cacheControl := got.Header().Get("Cache-Control"); cacheControl != tt.cacheControl {
			t.Errorf("%s: Cache-Control = %q, want %q", tt.path, cacheControl, tt.cacheControl)
		}
	}

	if got := get("/index.html"); got.Code != http.StatusMovedPermanently || got.Header().Get("Location") != "./" {
		t.Errorf("/index.html = %d to %q, want a redirect to ./", got.Code, got.Header().Get("Location"))
	}

	for _, path := range []string{"/assets", "/assets/", "/assets/.", "/x/../assets/", "/missing"} {
		if got := get(path); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "index-abc1.js") {
			t.Errorf("%s = %d %q, want 404", path, got.Code, got.Body.String())
		}
	}

	if err := os.Remove(filepath.Join(root, "index.html")); err != nil {
		t.Fatal(err)
	}
	if got := get("/"); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "sipeed.ico") {
		t.Errorf("/ without index.html = %d %q, want 404", got.Code, got.Body.String())
	}
}
