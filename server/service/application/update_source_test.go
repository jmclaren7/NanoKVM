package application

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func useUpdateServerConfig(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "application-update.json")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := updateServerConfigPath
	updateServerConfigPath = path
	t.Cleanup(func() { updateServerConfigPath = old })
}

func useLatestClient(t *testing.T, status int, body string) *[]string {
	t.Helper()
	var requested []string
	old := latestClient
	latestClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requested = append(requested, request.URL.Scheme+"://"+request.URL.Host+request.URL.Path)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    request,
		}, nil
	})}
	t.Cleanup(func() { latestClient = old })
	return &requested
}

func TestStableURLIsTheForkReleaseFeed(t *testing.T) {
	if !strings.HasPrefix(StableURL, "https://github.com/jmclaren7/NanoKVM/releases/") {
		t.Fatalf("StableURL = %q: online update must come from this fork's releases", StableURL)
	}
	if strings.Contains(StableURL, "sipeed") {
		t.Fatalf("StableURL = %q points at upstream", StableURL)
	}
}

func TestResolveUpdateBaseURLDefaultsToStable(t *testing.T) {
	useUpdateServerConfig(t, "")
	got, err := resolveUpdateBaseURL()
	if err != nil || got != StableURL {
		t.Fatalf("resolveUpdateBaseURL() = %q, %v; want %q", got, err, StableURL)
	}
}

func TestResolveUpdateBaseURLUsesEnabledHTTPSServer(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": true, "url": "https://updates.example/nanokvm/"}`)
	got, err := resolveUpdateBaseURL()
	if err != nil || got != "https://updates.example/nanokvm" {
		t.Fatalf("resolveUpdateBaseURL() = %q, %v", got, err)
	}
}

func TestStoredHTTPUpdateServerLoadsButIsNeverUsed(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": true, "url": "http://updates.example/nanokvm"}`)

	cfg, err := loadUpdateServerConfig()
	if err != nil {
		t.Fatalf("a configuration from an older build must still load: %v", err)
	}
	if !cfg.Enabled || cfg.URL != "http://updates.example/nanokvm" {
		t.Fatalf("stored configuration was altered: %+v", cfg)
	}
	if _, err := resolveUpdateBaseURL(); !errors.Is(err, errInsecureUpdateServer) {
		t.Fatalf("resolveUpdateBaseURL() error = %v, want errInsecureUpdateServer", err)
	}
}

func TestDisabledUpstreamServerIsNotOfferedBack(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": false, "url": "`+legacyUpstreamURL+`"}`)
	cfg, err := loadUpdateServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != StableURL {
		t.Fatalf("pre-filled URL = %q, want %q", cfg.URL, StableURL)
	}
}

func TestEnabledUpstreamServerIsTheOwnersChoice(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": true, "url": "`+legacyUpstreamURL+`"}`)
	got, err := resolveUpdateBaseURL()
	if err != nil || got != legacyUpstreamURL {
		t.Fatalf("resolveUpdateBaseURL() = %q, %v", got, err)
	}
}

func TestNormalizeUpdateServerURLRequiresHTTPS(t *testing.T) {
	for _, raw := range []string{
		"http://updates.example/nanokvm",
		"ftp://updates.example/nanokvm",
		"updates.example/nanokvm",
		"https://updates.example/nanokvm?x=1",
		"https://updates.example/nanokvm/latest.json",
	} {
		if _, err := normalizeUpdateServerURL(raw); err == nil {
			t.Errorf("normalizeUpdateServerURL(%q) was accepted", raw)
		}
	}
	got, err := normalizeUpdateServerURL(" https://user:pass@updates.example/nanokvm/ ")
	if err != nil || got != "https://user:pass@updates.example/nanokvm" {
		t.Fatalf("normalizeUpdateServerURL() = %q, %v", got, err)
	}
}

func TestUpdateServerConfigFromRequest(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		url     string
		want    UpdateServerConfig
		refused bool
	}{
		{name: "enable https", enabled: true, url: "https://updates.example/nanokvm/",
			want: UpdateServerConfig{Enabled: true, URL: "https://updates.example/nanokvm"}},
		{name: "enable http", enabled: true, url: "http://updates.example/nanokvm", refused: true},
		{name: "enable empty", enabled: true, url: "  ", refused: true},
		{name: "enable garbage", enabled: true, url: "not a url", refused: true},
		// The settings page sends the stored URL back when the switch is turned off.
		{name: "disable stored http", enabled: false, url: "http://updates.example/nanokvm",
			want: UpdateServerConfig{URL: StableURL}},
		{name: "disable garbage", enabled: false, url: "not a url",
			want: UpdateServerConfig{URL: StableURL}},
		{name: "disable empty", enabled: false, url: "",
			want: UpdateServerConfig{URL: StableURL}},
		{name: "disable upstream", enabled: false, url: legacyUpstreamURL,
			want: UpdateServerConfig{URL: StableURL}},
		{name: "disable keeps https", enabled: false, url: "https://updates.example/nanokvm",
			want: UpdateServerConfig{URL: "https://updates.example/nanokvm"}},
	}
	for _, tc := range cases {
		got, err := updateServerConfigFromRequest(tc.enabled, tc.url)
		if tc.refused {
			if err == nil {
				t.Errorf("%s: accepted as %+v", tc.name, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v; want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestStoredHTTPUpdateServerCanBeSwitchedOff(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": true, "url": "http://updates.example/nanokvm"}`)

	stored, err := loadUpdateServerConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := updateServerConfigFromRequest(false, stored.URL)
	if err != nil {
		t.Fatalf("switching off a stored http server was refused: %v", err)
	}
	if err := saveUpdateServerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := resolveUpdateBaseURL()
	if err != nil || got != StableURL {
		t.Fatalf("resolveUpdateBaseURL() = %q, %v; want %q", got, err, StableURL)
	}
}

func TestGetLatestReportsNoReleaseForTheForkFeed(t *testing.T) {
	useUpdateServerConfig(t, "")
	requested := useLatestClient(t, http.StatusNotFound, "Not Found")

	if _, err := getLatest(); !errors.Is(err, errNoPublishedRelease) {
		t.Fatalf("getLatest() error = %v, want errNoPublishedRelease", err)
	}
	if len(*requested) != 1 || (*requested)[0] != StableURL+"/latest.json" {
		t.Fatalf("requested %v, want the fork manifest", *requested)
	}
}

func TestGetLatestTreatsCustomServer404AsAnError(t *testing.T) {
	useUpdateServerConfig(t, `{"enabled": true, "url": "https://updates.example/nanokvm"}`)
	useLatestClient(t, http.StatusNotFound, "Not Found")

	_, err := getLatest()
	if err == nil || errors.Is(err, errNoPublishedRelease) {
		t.Fatalf("getLatest() error = %v, want a plain failure", err)
	}
}

func TestGetLatestBuildsThePackageURLFromTheSameBase(t *testing.T) {
	useUpdateServerConfig(t, "")
	manifest := `{"manifest_version":2,"version":"2.6.0","name":"nanokvm_2.6.0.tar.gz",` +
		`"sha512":"` + validLatest().Sha512 + `","size":10,"size_bytes":10,"unpacked_size_bytes":20}`
	useLatestClient(t, http.StatusOK, manifest)

	latest, err := getLatest()
	if err != nil {
		t.Fatal(err)
	}
	if want := StableURL + "/nanokvm_2.6.0.tar.gz"; latest.Url != want {
		t.Fatalf("package URL = %q, want %q", latest.Url, want)
	}
}

func TestEnsureNotDowngrade(t *testing.T) {
	cases := []struct {
		installed, offered string
		refused            bool
	}{
		{"2.5.4", "2.6.0", false},
		{"2.5.4", "2.5.5", false},
		{"2.5.4", "2.5.4", false},
		{"2.5.4\n", "2.5.4", false},
		{"2.5.4", "2.5.3", true},
		{"2.5.4", "2.4.9", true},
		{"2.5.4", "1.9.9", true},
		{"2.10.0", "2.9.0", true},
		{"2.9.0", "2.10.0", false},
		{"2.5.4", "2.5.4-rc.1", false},
		{"2.5.4-rc.1", "2.5.3", true},
		{"not-a-version", "1.0.0", false},
		{"", "1.0.0", false},
		{"2.5.4", "garbage", true},
	}
	for _, tc := range cases {
		err := ensureNotDowngrade(tc.installed, tc.offered)
		if (err != nil) != tc.refused {
			t.Errorf("ensureNotDowngrade(%q, %q) = %v, refused want %t", tc.installed, tc.offered, err, tc.refused)
		}
	}
}

func TestReadInstalledVersion(t *testing.T) {
	dir := t.TempDir()
	if got := readInstalledVersion(dir); got != "1.0.0" {
		t.Fatalf("missing version file: got %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "version"), []byte("2.5.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readInstalledVersion(dir); got != "2.5.4" {
		t.Fatalf("got %q, want 2.5.4", got)
	}
}
