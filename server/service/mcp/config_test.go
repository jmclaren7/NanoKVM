package mcpservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/service/controlmode"

	"github.com/gin-gonic/gin"
)

func useTestConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mcp.json")
	oldPath := configFilePath
	configFilePath = path
	t.Cleanup(func() { configFilePath = oldPath })
	return path
}

// newTestKey creates a key without an owner that never expires.
func newTestKey(t *testing.T, name string) (string, Key) {
	t.Helper()
	token, key, err := addKey(name, "", 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return token, key
}

func TestOnlyTheHashOfAKeyIsStored(t *testing.T) {
	path := useTestConfig(t)
	if cfg, err := loadConfig(); err != nil || len(cfg.Keys) != 0 {
		t.Fatalf("without a file: %+v, %v", cfg, err)
	}

	token, key := newTestKey(t, "Laptop")
	if !strings.HasPrefix(token, apiKeyPrefix) || len(token) < 48 {
		t.Fatalf("unexpected key %q", token)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), strings.TrimPrefix(token, apiKeyPrefix)) {
		t.Fatalf("the file holds the key in clear text: %s", data)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions of the file: %v, %v", info.Mode().Perm(), err)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if found, ok := cfg.find(token); !ok || found != key {
		t.Fatalf("found %+v, %v, want %+v", found, ok, key)
	}
	for _, wrong := range []string{"", token + "x", token[:len(token)-1], key.Hash, key.ID} {
		if _, ok := cfg.find(wrong); ok {
			t.Errorf("%q was accepted", wrong)
		}
	}
}

func TestKeyOfAnEarlierVersionKeepsWorking(t *testing.T) {
	path := useTestConfig(t)
	const token = "nag_mcp_from-an-earlier-version"
	if err := os.WriteFile(path, []byte(`{"apiKey": "`+token+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	accepted := func(when string) {
		t.Helper()
		cfg, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if key, ok := cfg.find(token); !ok || key.ID != sharedKeyID || key.expired(time.Now()) || len(cfg.Keys) != 1 {
			t.Fatalf("%s: %+v", when, cfg)
		}
	}

	accepted("before the file is rewritten")
	if err := HashSharedKey(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "earlier-version") {
		t.Fatalf("the clear text is still there: %s, %v", data, err)
	}
	accepted("after the file is rewritten")

	before, _ := os.Stat(path)
	if err := HashSharedKey(); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(path); !os.SameFile(before, after) {
		t.Fatal("the file was written again without a reason")
	}
}

func TestHashSharedKeyCreatesNoFile(t *testing.T) {
	path := useTestConfig(t)
	if err := HashSharedKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat = %v, want no file", err)
	}
}

func TestAddKeyRules(t *testing.T) {
	useTestConfig(t)
	now := time.Now()
	newTestKey(t, "Laptop")
	for _, test := range []struct {
		name string
		days int
		ok   bool
	}{
		{"", 0, false}, {"   ", 0, false}, {"laptop", 0, false}, {" Laptop ", 0, false}, {"two\nlines", 0, false},
		{"\x1b[31mred", 0, false}, {"broken \xff", 0, false}, {strings.Repeat("ü", maxKeyNameRunes+1), 0, false},
		{"negative", -1, false}, {"too long", maxKeyLifetimeDay + 1, false},
		{strings.Repeat("ü", maxKeyNameRunes), 0, true}, {"longest", maxKeyLifetimeDay, true}, {"Büro 2 (test)", 30, true},
	} {
		if _, _, err := addKey(test.name, "", test.days, now); (err == nil) != test.ok {
			t.Errorf("name %q, %d days: %v", test.name, test.days, err)
		}
	}

	for i := 4; i < maxKeys; i++ {
		newTestKey(t, fmt.Sprintf("key %d", i))
	}
	if _, _, err := addKey("one too many", "", 0, now); err == nil {
		t.Error("there is no limit on the number of keys")
	}
}

func TestKeyExpiry(t *testing.T) {
	useTestConfig(t)
	created := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	_, limited, err := addKey("30 days", "", 30, created)
	if err != nil {
		t.Fatal(err)
	}
	_, unlimited, err := addKey("no limit", "", 0, created)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"at once", created, false},
		{"clock set back a little", created.Add(-time.Hour), false},
		{"last moment", created.Add(30*24*time.Hour - time.Second), false},
		{"over", created.Add(30 * 24 * time.Hour), true},
		{"clock not set yet", time.Unix(3600, 0), true},
	} {
		if got := limited.expired(test.now); got != test.want {
			t.Errorf("%s: expired = %v, want %v", test.name, got, test.want)
		}
		if unlimited.expired(test.now) {
			t.Errorf("%s: a key without a limit has expired", test.name)
		}
	}
}

func TestRevokeKeysOfAccount(t *testing.T) {
	path := useTestConfig(t)
	if err := os.WriteFile(path, []byte(`{"apiKey": "shared"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, owner := range map[string]string{"a1": "alice", "a2": "alice", "b1": "bob"} {
		if _, _, err := addKey(name, owner, 0, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if count, err := RevokeKeysOf("alice"); err != nil || count != 3 {
		t.Fatalf("revoked %d, %v, want alice's two and the shared one", count, err)
	}
	cfg, err := loadConfig()
	if err != nil || len(cfg.Keys) != 1 || cfg.Keys[0].Name != "b1" {
		t.Fatalf("left over: %+v, %v", cfg, err)
	}
	if count, err := RevokeKeysOf("alice"); err != nil || count != 0 {
		t.Fatalf("second time: %d, %v", count, err)
	}
}

func TestLoadConfigRejectsCorruptJSON(t *testing.T) {
	path := useTestConfig(t)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(); err == nil {
		t.Fatal("expected corrupt config error")
	}
}

func TestAPIKeyMiddleware(t *testing.T) {
	useTestConfig(t)
	useTestActivity(t)
	control := controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/mcp", APIKeyMiddleware(control), func(c *gin.Context) {
		c.String(http.StatusOK, clientFrom(c.Request.Context()).key.Name)
	})
	request := func(header string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		router.ServeHTTP(recorder, req)
		return recorder
	}

	first, firstKey := newTestKey(t, "first")
	second, _ := newTestKey(t, "second")
	expired, _, err := addKey("expired", "", 1, time.Now().Add(-48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got := request("Bearer " + first).Code; got != http.StatusForbidden {
		t.Fatalf("disabled status = %d", got)
	}
	if err := control.SwitchToMCP(nil); err != nil {
		t.Fatal(err)
	}

	for _, header := range []string{"", first, "Basic " + first, "Bearer wrong", "Bearer " + expired} {
		if got := request(header).Code; got != http.StatusUnauthorized {
			t.Fatalf("header %q status = %d", header, got)
		}
	}
	if got := request("Bearer " + first); got.Code != http.StatusOK || got.Body.String() != "first" {
		t.Fatalf("first key: %d %q", got.Code, got.Body)
	}
	if _, err := removeKeys(func(key Key) (bool, error) { return key.ID == firstKey.ID, nil }); err != nil {
		t.Fatal(err)
	}
	if got := request("Bearer " + first).Code; got != http.StatusUnauthorized {
		t.Fatalf("revoked key status = %d", got)
	}
	if got := request("Bearer " + second); got.Code != http.StatusOK || got.Body.String() != "second" {
		t.Fatalf("the other key: %d %q", got.Code, got.Body)
	}

	// Wrong keys are slowed down, and a correct one still works.
	var last *httptest.ResponseRecorder
	for i := 0; i < maxRefusals; i++ {
		last = request("Bearer wrong")
	}
	if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") == "" {
		t.Fatalf("after many wrong keys: status = %d, Retry-After = %q", last.Code, last.Header().Get("Retry-After"))
	}
	if got := request("Bearer " + second).Code; got != http.StatusOK {
		t.Fatalf("correct key after many wrong ones: status = %d", got)
	}
	if got := activities.latest(); len(got) != 1 || got[0].Result != resultRefused || got[0].Count != 6+maxRefusals {
		t.Fatalf("activities: %+v", got)
	}
}

func TestSetConfigAPI(t *testing.T) {
	useTestConfig(t)
	control := controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff)
	releaseCalled := false
	gin.SetMode(gin.TestMode)
	service := NewService(control, func() error {
		releaseCalled = true
		return nil
	})
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/mcp/config", strings.NewReader(`{"enabled":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	service.SetConfig(c)
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	var response struct {
		Code int `json:"code"`
		Data struct {
			Enabled     bool   `json:"enabled"`
			ControlMode string `json:"controlMode"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Code != 0 || !response.Data.Enabled || response.Data.ControlMode != string(controlmode.ModeMCP) || !releaseCalled {
		t.Fatalf("unexpected response: %+v", response)
	}

	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/mcp/config", strings.NewReader(`{"enabled":false}`))
	c.Request.Header.Set("Content-Type", "application/json")
	service.SetConfig(c)
	if control.Current() != controlmode.ModeOff {
		t.Fatalf("mode after disabling MCP = %q, want off", control.Current())
	}
}

func TestSetConfigEnableReleaseFailureFailsClosed(t *testing.T) {
	useTestConfig(t)
	control := controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff)
	service := NewService(control, func() error { return errors.New("release failed") })

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/mcp/config", strings.NewReader(`{"enabled":true}`))
	c.Request.Header.Set("Content-Type", "application/json")
	service.SetConfig(c)

	if control.Current() != controlmode.ModeOff {
		t.Fatalf("mode after failed enable = %q, want off", control.Current())
	}
	var response struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Code != -2 || !strings.Contains(response.Msg, "release failed") {
		t.Fatalf("response = %+v, want the release failure", response)
	}
}
