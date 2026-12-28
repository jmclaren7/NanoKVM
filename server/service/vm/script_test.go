package vm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

var testLimits = scriptLimits{
	timeout: 10 * time.Second,
	output:  1 << 20,
	grace:   3 * time.Second,
}

func writeScript(t *testing.T, path string, content string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if condition() {
			return
		}
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// readPid waits for a script to write a complete line with a process id.
func readPid(t *testing.T, path string) int {
	t.Helper()
	pid := 0
	waitFor(t, "pid in "+path, func() bool {
		content, err := os.ReadFile(path)
		if err != nil || !strings.HasSuffix(string(content), "\n") {
			return false
		}
		pid, err = parsePid(string(content))
		return err == nil
	})
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

// isRunning does not count a zombie, which nothing may reap in a container.
func isRunning(pid int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	_, rest, _ := strings.Cut(string(stat), ") ")
	return !strings.HasPrefix(rest, "Z")
}

func TestScriptFileStaysInDirectory(t *testing.T) {
	for _, name := range []string{"a.sh", "my script.sh", "größe 脚本.py", "..a.sh", "a;b.sh", "$(b).sh"} {
		path, err := scriptFile("/scripts", name)
		if err != nil || filepath.Dir(path) != "/scripts" || filepath.Base(path) != name {
			t.Errorf("scriptFile(%q) = %q, %v", name, path, err)
		}
	}
	for _, name := range []string{"", ".", "..", "/", "a/", "../a.sh", "/etc/passwd", "sub/a.sh", "a.sh\x00"} {
		if path, err := scriptFile("/scripts", name); err == nil {
			t.Errorf("scriptFile(%q) = %q, want an error", name, path)
		}
	}
}

func TestForegroundScriptKeepsWhatWorked(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		file    string
		content string
		want    string
	}{
		{"stdout and stderr", "both.sh", "#!/bin/sh\necho out\necho err >&2\n", "out\nerr\n"},
		{"no interpreter line", "plain.sh", "echo \"$0\"\n", filepath.Join(dir, "plain.sh") + "\n"},
		{"empty file", "empty.sh", "", ""},
		{"script path as $0", "zero.sh", "#!/bin/sh\necho \"$0\"\n", filepath.Join(dir, "zero.sh") + "\n"},
		{"spaces and other alphabets", "my größe 脚本.sh", "#!/bin/sh\necho ok\n", "ok\n"},
		{"more than a pipe holds", "long.sh", "#!/bin/sh\nhead -c 300000 /dev/zero | tr '\\0' x\n", strings.Repeat("x", 300000)},
		{"waits for a background part", "wait.sh", "#!/bin/sh\n(sleep 0.1; echo late) &\necho early\n", "early\nlate\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := writeScript(t, filepath.Join(dir, test.file), test.content, 0o755)
			output, err := runScriptInForeground(path, testLimits)
			if err != nil {
				t.Fatal(err)
			}
			if output != test.want {
				t.Fatalf("output = %.80q, want %.80q", output, test.want)
			}
		})
	}
}

func TestScriptNameDoesNotReachAShell(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	t.Chdir(dir)

	path := writeScript(t, filepath.Join(dir, "a;touch marker;.sh"), "#!/bin/sh\necho ran\n", 0o755)
	output, err := runScriptInForeground(path, testLimits)
	if err != nil || output != "ran\n" {
		t.Fatalf("output = %q, err = %v", output, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("the script name was interpreted by a shell")
	}
}

func TestPythonScriptNeedsNoExecuteBit(t *testing.T) {
	bin := t.TempDir()
	writeScript(t, filepath.Join(bin, "python"), "#!/bin/sh\necho \"python:$1\"\n", 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	path := writeScript(t, filepath.Join(t.TempDir(), "My Tool.PY"), "print(1)\n", 0o644)
	output, err := runScriptInForeground(path, testLimits)
	if err != nil || output != "python:"+path+"\n" {
		t.Fatalf("output = %q, err = %v", output, err)
	}
}

func TestScriptFailuresAreReported(t *testing.T) {
	dir := t.TempDir()
	failing := writeScript(t, filepath.Join(dir, "fail.sh"), "#!/bin/sh\nexit 3\n", 0o755)
	notExecutable := writeScript(t, filepath.Join(dir, "mode.sh"), "#!/bin/sh\n", 0o644)

	var exitErr *exec.ExitError
	if _, err := runScriptInForeground(failing, testLimits); !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Errorf("failing script: err = %v", err)
	}
	for _, path := range []string{notExecutable, dir, filepath.Join(dir, "missing.sh")} {
		if _, err := runScriptInForeground(path, testLimits); err == nil {
			t.Errorf("%s ran in the foreground", path)
		}
		if err := runScriptInBackground(path); err == nil {
			t.Errorf("%s ran in the background", path)
		}
	}
}

func TestForegroundScriptTimeoutKillsTheGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	path := writeScript(t, filepath.Join(dir, "hang.sh"),
		"#!/bin/sh\nsh -c 'echo $$ > \"$0\"; exec sleep 60' '"+pidFile+"' &\nwait\n", 0o755)

	limits := testLimits
	limits.timeout = 2 * time.Second
	if _, err := runScriptInForeground(path, limits); !errors.Is(err, errScriptTimeout) {
		t.Fatalf("err = %v, want %v", err, errScriptTimeout)
	}
	child := readPid(t, pidFile)
	waitFor(t, "the child of the script to end", func() bool { return !isRunning(child) })
}

func TestForegroundScriptOutputLimitKillsTheGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	path := writeScript(t, filepath.Join(dir, "spam.sh"),
		"#!/bin/sh\necho $$ > '"+pidFile+"'\nwhile :; do echo spam; done\n", 0o755)

	limits := testLimits
	limits.output = 1000
	output, err := runScriptInForeground(path, limits)
	if !errors.Is(err, errScriptOutput) {
		t.Fatalf("err = %v, want %v", err, errScriptOutput)
	}
	if len(output) != limits.output {
		t.Fatalf("kept %d bytes, want %d", len(output), limits.output)
	}
	script := readPid(t, pidFile)
	waitFor(t, "the script to end", func() bool { return !isRunning(script) })
}

func TestForegroundScriptMayLeaveAProgramRunning(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	alive := filepath.Join(dir, "alive")
	path := writeScript(t, filepath.Join(dir, "daemon.sh"),
		"#!/bin/sh\n(sh -c 'echo $PPID' > '"+pidFile+"'; sleep 2; echo more; echo more; : > '"+alive+"'; exec sleep 60) &\necho started\n", 0o755)

	limits := testLimits
	limits.grace = 300 * time.Millisecond
	output, err := runScriptInForeground(path, limits)
	if err != nil || output != "started\n" {
		t.Fatalf("output = %q, err = %v", output, err)
	}

	// It still prints after the answer, which must not kill it.
	daemon := readPid(t, pidFile)
	waitFor(t, "the program to go on", func() bool {
		_, err := os.Stat(alive)
		return err == nil
	})
	if !isRunning(daemon) {
		t.Fatal("the program left in the background was killed")
	}
}

func scriptRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	previousScripts, previousAutostart := ScriptDirectory, autostartDirectory
	t.Cleanup(func() { ScriptDirectory, autostartDirectory = previousScripts, previousAutostart })
	root := t.TempDir()
	ScriptDirectory = filepath.Join(root, "scripts")
	autostartDirectory = filepath.Join(root, "autostart")
	for _, dir := range []string{ScriptDirectory, autostartDirectory, filepath.Join(ScriptDirectory, "sub"), filepath.Join(autostartDirectory, "sub")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	service := NewService()
	router := gin.New()
	router.POST("/script/upload", service.UploadScript)
	router.POST("/script/run", service.RunScript)
	router.DELETE("/script", service.DeleteScript)
	router.GET("/autostart/:name", service.GetAutostartContent)
	router.POST("/autostart/:name", service.UploadAutostart)
	router.DELETE("/autostart/:name", service.DeleteAutostart)
	return router
}

type apiResponse struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func serve(t *testing.T, router http.Handler, request *http.Request) apiResponse {
	t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var response apiResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("%s %s: status %d, body %q", request.Method, request.URL, recorder.Code, recorder.Body)
	}
	return response
}

func jsonRequest(t *testing.T, method string, target string, body any) *http.Request {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, target, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func uploadRequest(t *testing.T, name string, size int) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	content := "#!/bin/sh\necho \"hello from $0\"\n#"
	if _, err := part.Write([]byte(content + strings.Repeat("x", max(size-len(content), 0)))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/script/upload", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request
}

func TestScriptUploadRunAndDelete(t *testing.T) {
	router := scriptRouter(t)
	const name = "my 脚本.sh"

	if response := serve(t, router, uploadRequest(t, name, maxScriptSize)); response.Code != 0 {
		t.Fatalf("upload: %+v", response)
	}
	if response := serve(t, router, uploadRequest(t, "big.sh", maxScriptSize+1)); response.Code == 0 {
		t.Fatal("a script above the size limit was accepted")
	}
	if _, err := os.Stat(filepath.Join(ScriptDirectory, "big.sh")); !os.IsNotExist(err) {
		t.Fatal("a script above the size limit was saved")
	}

	response := serve(t, router, jsonRequest(t, "POST", "/script/run", gin.H{"name": name, "type": "foreground"}))
	if response.Code != 0 || !strings.Contains(string(response.Data), "hello from") {
		t.Fatalf("run: %+v", response)
	}
	if response := serve(t, router, jsonRequest(t, "POST", "/script/run", gin.H{"name": name, "type": "background"})); response.Code != 0 {
		t.Fatalf("run in background: %+v", response)
	}
	if response := serve(t, router, jsonRequest(t, "DELETE", "/script", gin.H{"name": name})); response.Code != 0 {
		t.Fatalf("delete: %+v", response)
	}
	if _, err := os.Stat(filepath.Join(ScriptDirectory, name)); !os.IsNotExist(err) {
		t.Fatal("the script was not deleted")
	}
}

func TestScriptHandlersRefuseOtherPaths(t *testing.T) {
	router := scriptRouter(t)
	outside := filepath.Join(filepath.Dir(ScriptDirectory), "outside.sh")
	marker := outside + ".ran"
	writeScript(t, outside, "#!/bin/sh\n: > '"+marker+"'\n", 0o755)

	names := []string{"../outside.sh", "sub/../../outside.sh", outside, "sub", "..", ".", "x.sh; " + outside}
	for _, name := range names {
		for _, mode := range []string{"foreground", "background"} {
			if response := serve(t, router, jsonRequest(t, "POST", "/script/run", gin.H{"name": name, "type": mode})); response.Code == 0 {
				t.Errorf("run %q in %s was accepted", name, mode)
			}
		}
		if response := serve(t, router, jsonRequest(t, "DELETE", "/script", gin.H{"name": name})); response.Code == 0 {
			t.Errorf("delete %q was accepted", name)
		}
	}
	for _, name := range []string{"..", "sub"} {
		if response := serve(t, router, httptest.NewRequest("DELETE", "/autostart/"+name, nil)); response.Code == 0 {
			t.Errorf("delete autostart %q was accepted", name)
		}
	}

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("a script outside the directory was run")
	}
	for _, path := range []string{outside, filepath.Join(ScriptDirectory, "sub"), filepath.Join(autostartDirectory, "sub")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s is gone: %v", path, err)
		}
	}
}

func TestAutostartContentLimit(t *testing.T) {
	router := scriptRouter(t)

	content := strings.Repeat("x", maxAutostartSize)
	if response := serve(t, router, jsonRequest(t, "POST", "/autostart/S99%20mine", gin.H{"content": content})); response.Code != 0 {
		t.Fatalf("upload: %+v", response)
	}
	if response := serve(t, router, jsonRequest(t, "POST", "/autostart/S99%20mine", gin.H{"content": content + "x"})); response.Code == 0 {
		t.Fatal("content above the limit was accepted")
	}
	// The refused upload must not have truncated the file.
	if info, err := os.Stat(filepath.Join(autostartDirectory, "S99 mine")); err != nil || info.Size() != maxAutostartSize {
		t.Fatalf("saved file: %v, %v", info, err)
	}
	if response := serve(t, router, httptest.NewRequest("DELETE", "/autostart/S99%20mine", nil)); response.Code != 0 {
		t.Fatalf("delete: %+v", response)
	}
}
