package vm

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ignoredSignals returns the hang-up and broken-pipe bits of a SigIgn line.
func ignoredSignals(t *testing.T, status string) uint64 {
	t.Helper()
	match := regexp.MustCompile(`SigIgn:\s*([0-9a-f]+)`).FindStringSubmatch(status)
	if match == nil {
		t.Fatalf("no SigIgn in %q", status)
	}
	mask, err := strconv.ParseUint(match[1], 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	return mask & (1<<0 | 1<<12)
}

// A restart that is typed in the web terminal, or run by a script in the web UI,
// loses its terminal or its pipe as soon as the old server is gone.
func TestRestartSurvivesTheEndOfTheServerItWasStartedFrom(t *testing.T) {
	needsUnprivilegedUser(t)
	content, err := os.ReadFile(filepath.Join(kvmapp, "system/init.d/S95nanokvm"))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []string{"broken pipe", "file"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			path := func(name string) string { return filepath.Join(root, name) }
			_, body, _ := strings.Cut(string(content), "\n")
			body = regexp.MustCompile(`/(tmp|run|kvmapp|etc|root|boot|sys)/`).ReplaceAllString(body, root+"/$1/")
			script := path("S95nanokvm")
			writeTestFile(t, script, "#!/bin/sh\n"+body)

			// Ending the server hangs up the script, as closing its terminal does.
			writeTestFile(t, path("bin/killall"), "#!/bin/sh\nrm -f '"+root+"/running-'\"$2\"\nkill -HUP $PPID\n")
			writeTestFile(t, path("bin/pidof"), "#!/bin/sh\n[ -e '"+root+"/running-'\"$1\" ]\n")
			for _, name := range []string{"flock", "reboot", "sync"} {
				writeTestFile(t, path("bin/"+name), "#!/bin/sh\n")
			}
			writeTestFile(t, path("etc/init.d/S16lontium"), "#!/bin/sh\necho loading\nexit 0\n")
			writeTestFile(t, path("kvmapp/kvm_system/kvm_system"), "#!/bin/sh\n")
			writeTestFile(t, path("kvmapp/server/NanoKVM-Server"), "#!/bin/sh\n"+
				"output=$(readlink /proc/$$/fd/1)\necho \"$output $(grep SigIgn /proc/$$/status)\" > '"+root+"/new'\n"+
				"mv '"+root+"/new' '"+root+"/started'\n")
			for _, name := range []string{"running-NanoKVM-Server", "running-kvm_system", "run/lock", "tmp/lock"} {
				writeTestFile(t, path(name), "")
			}

			command := exec.Command("sh", script, "restart")
			command.Env = append(os.Environ(), "PATH="+path("bin")+":"+os.Getenv("PATH"))
			want := "/dev/null"
			if test == "file" {
				want = path("log")
				output, err := os.Create(want)
				if err != nil {
					t.Fatal(err)
				}
				defer output.Close()
				command.Stdout = output
			} else {
				reader, writer, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				reader.Close()
				defer writer.Close()
				command.Stdout = writer
			}
			// Nothing can read the status, or the final "OK", once the pipe is broken.
			if err := command.Run(); err != nil && test == "file" {
				t.Errorf("restart: %v", err)
			}

			var started []byte
			for range 200 {
				if started, err = os.ReadFile(path("started")); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil {
				t.Fatal("the server was not started again")
			}
			if stdout, _, _ := strings.Cut(string(started), " "); stdout != want {
				t.Errorf("the new server writes to %q, want %q", stdout, want)
			}
			own, err := os.ReadFile("/proc/self/status")
			if err != nil {
				t.Fatal(err)
			}
			if ignored := ignoredSignals(t, string(started)) &^ ignoredSignals(t, string(own)); ignored != 0 {
				t.Errorf("the new server ignores signals %#x", ignored)
			}
		})
	}
}
