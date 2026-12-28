package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
)

type endlessBody struct{}

func (endlessBody) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}

// The limit has to hold before the login check, so no request here logs in and
// no handler that needs a login runs.
func TestEveryRouteLimitsItsBody(t *testing.T) {
	conf := config.GetInstance()
	authentication := conf.Authentication
	conf.Authentication = "enable"
	defer func() { conf.Authentication = authentication }()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	Init(r)

	send := func(method, path string, length int64) int {
		req := httptest.NewRequest(method, path, io.NopCloser(endlessBody{}))
		req.ContentLength = length
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, req)
		return recorder.Code
	}

	param := regexp.MustCompile(`:\w+`)
	registered := map[string]bool{}
	for _, route := range append(r.Routes(), gin.RouteInfo{Method: http.MethodPost, Path: "/unknown"}) {
		key := route.Method + " " + route.Path
		registered[key] = true
		path := param.ReplaceAllString(route.Path, "name")

		limit, listed := bodyLimits[key]
		if !listed {
			limit = middleware.DefaultBodyLimit
			if status := send(route.Method, path, -1); status != http.StatusRequestEntityTooLarge {
				t.Errorf("%s with an endless body: status %d, want 413", key, status)
			}
		} else if status := send(route.Method, path, limit); status == http.StatusRequestEntityTooLarge {
			t.Errorf("%s refuses a body of %d bytes", key, limit)
		}
		if status := send(route.Method, path, limit+1); status != http.StatusRequestEntityTooLarge {
			t.Errorf("%s with %d bytes: status %d, want 413", key, limit+1, status)
		}
	}

	// A renamed route would silently fall back to the default limit.
	for key := range bodyLimits {
		if !registered[key] {
			t.Errorf("the limit for %q matches no route", key)
		}
	}
	if len(registered) < 50 {
		t.Errorf("only %d routes were checked", len(registered))
	}
}
