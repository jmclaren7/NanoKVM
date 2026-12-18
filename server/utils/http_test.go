package utils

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

func testDownloadClient(body, contentType string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{contentType}},
			Body:          io.NopCloser(strings.NewReader(body)),
			ContentLength: int64(len(body)),
			Request:       request,
		}, nil
	})}
}

func TestDownloadPreflightRunsBeforeTargetCreation(t *testing.T) {
	oldClient := downloadClient
	downloadClient = testDownloadClient("package", "application/x-compressed; charset=binary")
	defer func() { downloadClient = oldClient }()

	target := filepath.Join(t.TempDir(), "package.tar.gz")
	req, err := http.NewRequest(http.MethodGet, "https://updates.example/package", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Download(req, target, 1024, func(int64) error { return errors.New("no space") })
	if err == nil {
		t.Fatal("download succeeded despite failed preflight")
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Fatalf("target was created before preflight: %v", statErr)
	}
}

func TestDownloadRemovesPartialFileAndReportsWrittenBytes(t *testing.T) {
	oldClient := downloadClient
	downloadClient = testDownloadClient("12345", "application/gzip")
	defer func() { downloadClient = oldClient }()

	request := func() *http.Request {
		req, err := http.NewRequest(http.MethodGet, "https://updates.example/package", nil)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	target := filepath.Join(t.TempDir(), "package.tar.gz")
	if _, err := Download(request(), target, 4, nil); err == nil {
		t.Fatal("oversized download was accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("partial file remains: %v", err)
	}
	info, err := Download(request(), target, 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.Written != 5 {
		t.Fatalf("written = %d, want 5", info.Written)
	}
}

func redirectRequest(t *testing.T, rawURL string, authorization string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	return req
}

func TestUpdateRedirectFollowsHTTPSAcrossHosts(t *testing.T) {
	// A GitHub release asset answers with a redirect to another HTTPS host.
	via := []*http.Request{redirectRequest(t, "https://github.com/owner/repo/releases/latest/download/latest.json", "")}
	next := redirectRequest(t, "https://release-assets.example/latest.json", "")
	if err := checkUpdateRedirect(next, via); err != nil {
		t.Fatalf("HTTPS redirect was refused: %v", err)
	}
}

func TestUpdateRedirectRefusesDowngradeToHTTP(t *testing.T) {
	via := []*http.Request{redirectRequest(t, "https://updates.example/latest.json", "")}
	next := redirectRequest(t, "http://updates.example/latest.json", "")
	err := checkUpdateRedirect(next, via)
	if err == nil || errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect to http was not refused: %v", err)
	}
}

func TestUpdateRedirectIsBounded(t *testing.T) {
	var via []*http.Request
	for range maxUpdateRedirects {
		via = append(via, redirectRequest(t, "https://updates.example/a", ""))
	}
	if err := checkUpdateRedirect(redirectRequest(t, "https://updates.example/b", ""), via); err == nil {
		t.Fatal("redirect loop was not stopped")
	}
}

func TestUpdateRedirectKeepsCredentialsOnTheSameHostOnly(t *testing.T) {
	via := []*http.Request{redirectRequest(t, "https://updates.example/latest.json", "Basic abc")}

	same := redirectRequest(t, "https://updates.example/other/latest.json", "")
	if err := checkUpdateRedirect(same, via); err != nil {
		t.Fatal(err)
	}
	if same.Header.Get("Authorization") != "Basic abc" {
		t.Fatal("credentials were dropped on a same-host redirect")
	}

	other := redirectRequest(t, "https://elsewhere.example/latest.json", "")
	if err := checkUpdateRedirect(other, via); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("cross-host redirect with credentials: err = %v", err)
	}
	if other.Header.Get("Authorization") != "" {
		t.Fatal("credentials leaked to another host")
	}
}
