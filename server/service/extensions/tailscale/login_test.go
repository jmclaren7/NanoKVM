package tailscale

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeTailscale puts a tailscale on the path that logs its arguments, and
// answers a login with the given shell commands.
func fakeTailscale(t *testing.T, login string) (started func() int) {
	t.Helper()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho \"$*\" >> '" + logFile + "'\n[ \"$1\" = login ] || exit 0\n" + login + "\n"
	if err := os.WriteFile(filepath.Join(dir, "tailscale"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Cleanup(cancelLogin)

	return func() int {
		content, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(content), "login --accept-dns=false --timeout=10m\n")
	}
}

func TestLoginsShareOneProcess(t *testing.T) {
	started := fakeTailscale(t, `sleep 0.2
echo "To authenticate, visit:" >&2
echo >&2
printf '\thttps://login.tailscale.com/a/%s\n' $$ >&2
exec sleep 60`)

	urls := make([]string, 5)
	var group sync.WaitGroup
	for i := range urls {
		group.Go(func() {
			url, err := NewCli().Login()
			if err != nil {
				t.Error(err)
			}
			urls[i] = url
		})
	}
	group.Wait()

	for _, url := range urls {
		if url != urls[0] || !strings.HasPrefix(url, "https://login.tailscale.com/a/") {
			t.Fatalf("urls = %q", urls)
		}
	}
	if got := started(); got != 1 {
		t.Fatalf("%d login processes were started", got)
	}

	// After a logout the old URL is of no use.
	pending := currentLogin
	if err := NewCli().Logout(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pending.done:
	default:
		t.Fatal("the login process survived a logout")
	}
	if url, err := NewCli().Login(); err != nil || url == urls[0] {
		t.Fatalf("login after logout: %q, %v", url, err)
	}
}

func TestFailedLoginCanBeRetried(t *testing.T) {
	started := fakeTailscale(t, "echo failed >&2\nexit 1")

	for want := 1; want <= 3; want++ {
		if url, err := NewCli().Login(); err == nil {
			t.Fatalf("url = %q, want an error", url)
		}
		if got := started(); got != want {
			t.Fatalf("%d login processes after %d attempts", got, want)
		}
	}
}

func TestLoginProcessEndsByItself(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "success")
	// Messages after the URL must not end the process early.
	fakeTailscale(t, "echo https://login.tailscale.com/a/1 >&2\nsleep 0.2\necho Success. >&2\n: > '"+marker+"'")

	if _, err := NewCli().Login(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-currentLogin.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the login process did not end")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the login process was cut off: %v", err)
	}
}
