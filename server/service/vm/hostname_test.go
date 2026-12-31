package vm

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const bootScript = "../../../kvmapp/system/init.d/S10uuid"

// writeTestFile also creates the directories. The file can be run, for tests that
// need a script.
func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path string, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != want {
		t.Errorf("%s has mode %o, want %o", filepath.Base(path), info.Mode().Perm(), want)
	}
}

func assertDirEntries(t *testing.T, dir string, want int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != want {
		t.Errorf("%s holds %d files, want %d: %v", filepath.Base(dir), len(entries), want, entries)
	}
}

func newHostnameFiles(t *testing.T, etc string, hosts string) hostnameFiles {
	t.Helper()
	root := t.TempDir()
	files := hostnameFiles{
		boot:  filepath.Join(root, "boot/hostname"),
		etc:   filepath.Join(root, "etc/hostname"),
		hosts: filepath.Join(root, "etc/hosts"),
	}
	if err := os.MkdirAll(filepath.Dir(files.boot), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, files.etc, etc)
	writeTestFile(t, files.hosts, hosts)
	return files
}

func TestHostnamePattern(t *testing.T) {
	valid := []string{"a", "7", "kvm-ab12", "KVM", "a--b", strings.Repeat("a", 63)}
	for _, name := range valid {
		if !hostnamePattern.MatchString(name) {
			t.Errorf("%q was rejected", name)
		}
	}
}

// postHostname sends a request to SetHostname, which works on files and applies
// the name through applied instead of the machine that runs the tests.
func postHostname(t *testing.T, files hostnameFiles, name string) (response string, applied []string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	savedFiles, savedApply := systemHostname, applyHostname
	defer func() { systemHostname, applyHostname = savedFiles, savedApply }()
	systemHostname = files
	applyHostname = func(path string) error {
		applied = append(applied, path)
		return nil
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body := url.Values{"Hostname": {name}}.Encode()
	c.Request = httptest.NewRequest(http.MethodPost, "/api/vm/hostname", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	NewService().SetHostname(c)
	return recorder.Body.String(), applied
}

func TestSetHostname(t *testing.T) {
	files := newHostnameFiles(t, "kvm-ab12\n", "127.0.1.1\tkvm-ab12\n")

	response, applied := postHostname(t, files, "office")

	if !strings.Contains(response, `"code":0`) {
		t.Errorf("response %s", response)
	}
	if len(applied) != 1 || applied[0] != files.etc {
		t.Errorf("applied %q, want %q", applied, files.etc)
	}
	assertFile(t, files.boot, "office")
	assertFile(t, files.etc, "office")
	assertFile(t, files.hosts, "127.0.1.1\toffice\n")
}

func TestSetHostnameRejectsInvalidNames(t *testing.T) {
	files := newHostnameFiles(t, "kvm-ab12\n", "127.0.1.1\tkvm-ab12\n")

	invalid := []string{
		"", " ", "-kvm", "kvm-", "-", "my_kvm", "kvm.lan", "kvm.", "my kvm", " kvm", "kvm\n", "kvm\r\n",
		"kvm\n10.0.0.1 example.com", "kvm/g;s/a", "$(reboot)", "`reboot`", "kvm;reboot", "kvm&", "kvmé",
		"kvm\x00", strings.Repeat("a", 64),
	}
	for _, name := range invalid {
		response, applied := postHostname(t, files, name)
		if !strings.Contains(response, `"code":-1`) || len(applied) != 0 {
			t.Errorf("%q: response %s, applied %q", name, response, applied)
		}
	}

	assertFile(t, files.etc, "kvm-ab12\n")
	assertFile(t, files.hosts, "127.0.1.1\tkvm-ab12\n")
	if _, err := os.Stat(files.boot); !os.IsNotExist(err) {
		t.Errorf("the boot file was touched: %v", err)
	}
}

func TestSetHostnameFiles(t *testing.T) {
	files := newHostnameFiles(t, "kvm-ab12\n", "127.0.0.1\tlocalhost\n127.0.1.1\tkvm-ab12\n")
	if err := os.Chmod(files.hosts, 0o640); err != nil {
		t.Fatal(err)
	}

	if err := files.set("office"); err != nil {
		t.Fatal(err)
	}

	assertFile(t, files.boot, "office")
	assertFile(t, files.etc, "office")
	assertFile(t, files.hosts, "127.0.0.1\tlocalhost\n127.0.1.1\toffice\n")
	assertMode(t, files.boot, 0o644)
	assertMode(t, files.hosts, 0o640)
	assertDirEntries(t, filepath.Dir(files.boot), 1)
	assertDirEntries(t, filepath.Dir(files.etc), 2)
}

func TestSetHostnameCreatesMissingFiles(t *testing.T) {
	files := newHostnameFiles(t, "", "")
	for _, path := range []string{files.etc, files.hosts} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}

	if err := files.set("office"); err != nil {
		t.Fatal(err)
	}

	assertFile(t, files.boot, "office")
	assertFile(t, files.etc, "office")
	assertFile(t, files.hosts, "127.0.1.1\toffice\n")
	assertMode(t, files.hosts, 0o644)
}

// The server and the boot script each rewrite /etc/hosts, so both run these.
var hostsTests = []struct {
	name    string
	oldName string
	newName string
	hosts   string
	want    string
}{
	{
		name:    "own line",
		oldName: "kvm-ab12", newName: "office",
		hosts: "127.0.0.1\tlocalhost\n127.0.1.1\tkvm-ab12\n",
		want:  "127.0.0.1\tlocalhost\n127.0.1.1\toffice\n",
	},
	{
		name:    "unrelated lines that contain the name",
		oldName: "kvm", newName: "office",
		hosts: "# kvm\n192.168.1.5  kvm kvm.lan\n127.0.1.1 kvm\n10.0.0.7 kvm-backup\n",
		want:  "# kvm\n192.168.1.5  kvm kvm.lan\n127.0.1.1\toffice\n10.0.0.7 kvm-backup\n",
	},
	{
		name:    "aliases and comment on the own line",
		oldName: "kvm", newName: "office",
		hosts: "127.0.1.1 kvm kvm.lan kvm-2 # kvm\n",
		want:  "127.0.1.1\toffice\tkvm.lan\tkvm-2\t#\tkvm\n",
	},
	{
		name:    "name only in a comment",
		oldName: "kvm", newName: "office",
		hosts: "127.0.1.1 other # kvm office\n",
		want:  "127.0.1.1 other # kvm office\n127.0.1.1\toffice\n",
	},
	{
		name:    "missing line",
		oldName: "kvm", newName: "office",
		hosts: "127.0.0.1 localhost\n",
		want:  "127.0.0.1 localhost\n127.0.1.1\toffice\n",
	},
	{
		name:    "missing line and final newline",
		oldName: "kvm", newName: "office",
		hosts: "127.0.0.1 localhost",
		want:  "127.0.0.1 localhost\n127.0.1.1\toffice\n",
	},
	{
		name:    "already renamed",
		oldName: "kvm", newName: "office",
		hosts: "127.0.1.1  office\n",
		want:  "127.0.1.1  office\n",
	},
	{
		name:    "localhost as the old name",
		oldName: "localhost", newName: "office",
		hosts: "127.0.0.1 localhost\n127.0.1.1 localhost\n",
		want:  "127.0.0.1 localhost\n127.0.1.1\toffice\n",
	},
	{
		name:    "Windows line ending",
		oldName: "kvm", newName: "office",
		hosts: "127.0.1.1 kvm\r\n",
		want:  "127.0.1.1\toffice\n",
	},
	{
		name:    "names that are equal as numbers",
		oldName: "10", newName: "office",
		hosts: "127.0.1.1 1e1 010 10\n",
		want:  "127.0.1.1\t1e1\t010\toffice\n",
	},
	{
		name:    "empty old name",
		oldName: "", newName: "office",
		hosts: "127.0.0.1 localhost\n\n127.0.1.1 kvm\n",
		want:  "127.0.0.1 localhost\n\n127.0.1.1 kvm\n127.0.1.1\toffice\n",
	},
}

func TestUpdateHosts(t *testing.T) {
	for _, test := range hostsTests {
		t.Run(test.name, func(t *testing.T) {
			if got := updateHosts(test.hosts, test.oldName, test.newName); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

// bootRoot is a device root directory for the boot script S10uuid.
type bootRoot struct {
	dir    string
	script string
}

func newBootRoot(t *testing.T) bootRoot {
	t.Helper()
	// The script renames the machine and restarts its network. Without root it
	// cannot do that, even if a stand-in below fails.
	if os.Geteuid() == 0 {
		t.Skip("not running the boot script as root")
	}
	source, err := os.ReadFile(bootScript)
	if err != nil {
		t.Fatal(err)
	}

	root := bootRoot{dir: t.TempDir()}
	replacer := strings.NewReplacer(
		"/boot/", root.dir+"/boot/",
		"/etc/", root.dir+"/etc/",
		"/sys/", root.dir+"/sys/",
		"/device_key", root.dir+"/device_key",
	)
	// Functions, not files on PATH: some BusyBox shells run their own hostname,
	// ifconfig and ip before they look at PATH.
	var stubs strings.Builder
	for _, name := range []string{"hostname", "ifconfig", "ip"} {
		stubs.WriteString(name + "() { echo \"" + name + " [$#] $*\" >> '" + root.dir + "/calls'; }\n")
	}
	root.script = root.dir + "/S10uuid"
	writeTestFile(t, root.script, stubs.String()+replacer.Replace(string(source)))

	writeTestFile(t, root.dir+"/boot/eth.mac", "48:da:35:6f:12:34\n")
	writeTestFile(t, root.dir+"/etc/hostname", "kvm-ab12\n")
	writeTestFile(t, root.dir+"/etc/hosts", "127.0.0.1\tlocalhost\n127.0.1.1\tkvm-ab12\n")
	writeTestFile(t, root.dir+"/sys/class/cvi-base/base_uid", "UID: 1_2\n")
	return root
}

func (r bootRoot) start(t *testing.T) (calls string) {
	t.Helper()
	command := exec.Command("sh", r.script, "start")
	command.Dir = r.dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("S10uuid: %v\n%s", err, output)
	}

	data, err := os.ReadFile(r.dir + "/calls")
	if err != nil {
		t.Fatal(err)
	}
	calls = string(data)
	if !strings.Contains(calls, "ip [5] link set eth0 address 48:da:35:6f:12:34\n") ||
		!strings.HasSuffix(calls, "ifconfig [2] eth0 up\n") {
		t.Errorf("the MAC address was not set:\n%s\n%s", calls, output)
	}
	return calls
}

func TestBootScriptUpdatesHosts(t *testing.T) {
	for _, test := range hostsTests {
		t.Run(test.name, func(t *testing.T) {
			root := newBootRoot(t)
			writeTestFile(t, root.dir+"/boot/hostname", test.newName)
			writeTestFile(t, root.dir+"/etc/hostname", test.oldName)
			writeTestFile(t, root.dir+"/etc/hosts", test.hosts)
			if err := os.Chmod(root.dir+"/etc/hosts", 0o640); err != nil {
				t.Fatal(err)
			}

			calls := root.start(t)

			if !strings.HasPrefix(calls, "hostname [1] "+test.newName+"\n") {
				t.Errorf("calls:\n%s", calls)
			}
			assertFile(t, root.dir+"/etc/hosts", test.want)
			assertFile(t, root.dir+"/etc/hostname", test.newName+"\n")
			assertMode(t, root.dir+"/etc/hosts", 0o640)
			assertDirEntries(t, root.dir+"/etc", 2)
		})
	}
}

func TestBootScriptReadsAnyHostnameFile(t *testing.T) {
	// The test's base_uid gives this suffix.
	const generated = "kvm-2872"

	tests := []struct {
		name   string
		boot   string
		prefix string
		want   string
	}{
		{name: "valid", boot: "office", want: "office"},
		{name: "trailing newline", boot: "office\n", want: "office"},
		{name: "written on Windows", boot: "office\r\n", want: "office"},
		{name: "UTF-8 byte order mark", boot: "\xef\xbb\xbfoffice\r\n", want: "office"},
		{name: "UTF-16", boot: "\xff\xfeo\x00f\x00f\x00\r\x00\n\x00", want: "off"},
		{name: "underscore and dot stay", boot: "my_kvm.lan\n", want: "my_kvm.lan"},
		{name: "space", boot: "my kvm", want: "mykvm"},
		{name: "extra lines", boot: "office\n10.0.0.1 example.com\n", want: "office"},
		{name: "option", boot: "-F /etc/passwd", want: "Fetcpasswd"},
		{name: "sed and shell syntax", boot: "a/b&c\\d*$(reboot)`x`;'\"", want: "abcdrebootx"},
		{name: "too long", boot: strings.Repeat("a", 80), want: strings.Repeat("a", 63)},
		{name: "empty", boot: "", want: generated},
		{name: "blank line", boot: "\r\n", want: generated},
		{name: "nothing usable", boot: "../ * ?\n", want: generated},
		{name: "prefix", prefix: "lab\r\n", want: "lab-2872"},
		{name: "prefix with syntax", prefix: "* a/b\nc", want: "ab-2872"},
		{name: "empty prefix", prefix: "\n", want: generated},
		{name: "long prefix", prefix: strings.Repeat("a", 80), want: strings.Repeat("a", 58) + "-2872"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := newBootRoot(t)
			if test.prefix != "" {
				writeTestFile(t, root.dir+"/boot/hostname.prefix", test.prefix)
			} else {
				writeTestFile(t, root.dir+"/boot/hostname", test.boot)
			}

			calls := root.start(t)

			if !strings.HasPrefix(calls, "hostname [1] "+test.want+"\n") {
				t.Errorf("calls:\n%s", calls)
			}
			assertFile(t, root.dir+"/etc/hostname", test.want+"\n")
			assertFile(t, root.dir+"/etc/hosts", "127.0.0.1\tlocalhost\n127.0.1.1\t"+test.want+"\n")
		})
	}
}

func TestBootScriptWithoutAChipID(t *testing.T) {
	root := newBootRoot(t)
	if err := os.Remove(root.dir + "/sys/class/cvi-base/base_uid"); err != nil {
		t.Fatal(err)
	}

	root.start(t)

	assertFile(t, root.dir+"/etc/hostname", "kvm-0000\n")
}

func TestBootScriptLeavesMatchingNameAlone(t *testing.T) {
	root := newBootRoot(t)
	writeTestFile(t, root.dir+"/boot/hostname", "kvm-ab12\r\n")
	writeTestFile(t, root.dir+"/etc/hosts", "127.0.0.1 localhost\n")

	if calls := root.start(t); strings.Contains(calls, "hostname") {
		t.Errorf("calls:\n%s", calls)
	}
	assertFile(t, root.dir+"/etc/hosts", "127.0.0.1 localhost\n")
}

func TestBootScriptReplacesDamagedEtcHostname(t *testing.T) {
	for _, damaged := range []string{"", "\n", "a b\nc\n", "s/x/y/g", "* ?"} {
		root := newBootRoot(t)
		writeTestFile(t, root.dir+"/boot/hostname", "office")
		writeTestFile(t, root.dir+"/etc/hostname", damaged)

		root.start(t)

		assertFile(t, root.dir+"/etc/hostname", "office\n")
		assertFile(t, root.dir+"/etc/hosts", "127.0.0.1\tlocalhost\n127.0.1.1\tkvm-ab12\n127.0.1.1\toffice\n")
	}
}
