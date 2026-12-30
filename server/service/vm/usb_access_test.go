package vm

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// useUSBAccessFiles points the setting and the script to a directory. The
// script records its calls and fails while the file "broken" exists.
func useUSBAccessFiles(t *testing.T) (root string) {
	t.Helper()
	root = t.TempDir()
	originalFile, originalScript := usbAccessFile, usbFirewallScript
	t.Cleanup(func() { usbAccessFile, usbFirewallScript = originalFile, originalScript })

	usbAccessFile = filepath.Join(root, "kvm/usb_access")
	usbFirewallScript = filepath.Join(root, "firewall")
	writeTestFile(t, usbFirewallScript, "#!/bin/sh\ncat '"+usbAccessFile+"' >> '"+root+"/applied'\n[ ! -e '"+root+"/broken' ]\n")
	return root
}

func setUSBAccessFrom(t *testing.T, remoteAddress, body string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	context.Request.Header.Set("Content-Type", "application/json")
	context.Request.RemoteAddr = remoteAddress
	(&Service{}).SetUSBAccess(context)
	return recorder.Body.String()
}

func TestSetUSBAccess(t *testing.T) {
	root := useUSBAccessFiles(t)
	const client = "192.0.2.7:4000"

	if usbAccessAllowed() {
		t.Fatal("access is allowed without a setting")
	}
	for _, step := range []struct {
		body string
		want bool
	}{{`{"allow":true}`, true}, {`{"allow":false}`, false}} {
		if rsp := setUSBAccessFrom(t, client, step.body); !strings.Contains(rsp, `"code":0`) {
			t.Fatalf("%s: %s", step.body, rsp)
		}
		if usbAccessAllowed() != step.want {
			t.Fatalf("%s: allowed = %v", step.body, !step.want)
		}
	}
	if applied, _ := os.ReadFile(filepath.Join(root, "applied")); string(applied) != "allow\nblock\n" {
		t.Fatalf("the firewall script saw %q", applied)
	}
	if rsp := setUSBAccessFrom(t, client, `{}`); strings.Contains(rsp, `"code":0`) {
		t.Fatal("a request without a value was accepted")
	}

	// What the setting says has to be true, so it stays if the rules fail.
	for _, allowed := range []bool{true, false} {
		if err := writeUSBAccess(allowed); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(root, "broken"), "")
		body := `{"allow":true}`
		if allowed {
			body = `{"allow":false}`
		}
		if rsp := setUSBAccessFrom(t, client, body); strings.Contains(rsp, `"code":0`) || usbAccessAllowed() != allowed {
			t.Fatalf("failed change from %v: %s, allowed = %v", allowed, rsp, usbAccessAllowed())
		}
	}
}

func TestUSBAccessCannotBeBlockedOverUSB(t *testing.T) {
	useUSBAccessFiles(t)
	if err := writeUSBAccess(true); err != nil {
		t.Fatal(err)
	}
	if rsp := setUSBAccessFrom(t, "[fe80::1%usb0]:4000", `{"allow":false}`); strings.Contains(rsp, `"code":0`) || !usbAccessAllowed() {
		t.Fatalf("a client on the USB network blocked itself: %s", rsp)
	}

	networks := []net.Addr{
		&net.IPNet{IP: net.ParseIP("10.7.8.1"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
	}
	for address, want := range map[string]bool{
		"10.7.8.100":        true,
		"::ffff:10.7.8.100": true, // what a dual-stack listener reports
		"10.7.9.100":        false,
		"fe80::2%eth0":      false,
	} {
		if got := containsAddress(networks, netip.MustParseAddr(address)); got != want {
			t.Fatalf("containsAddress(%s) = %v, want %v", address, got, want)
		}
	}
}

// deviceScript returns the content of a script of the device with every path
// moved below root. Commands that change the system become functions, which come
// before programs and BusyBox applets and only write their name and arguments to
// root/commands.
func deviceScript(t *testing.T, root, name string, commands ...string) string {
	t.Helper()
	needsUnprivilegedUser(t)
	content, err := os.ReadFile(filepath.Join(kvmapp, "system", name))
	if err != nil {
		t.Fatal(err)
	}
	paths := regexp.MustCompile("(^|[\\s\"'=(|<>])/(etc|sys|boot|kvmapp|proc|data|mnt|run|usr|var|tmp|root)\\b")
	_, body, _ := strings.Cut(string(content), "\n")
	body = paths.ReplaceAllString(body, "${1}"+root+"/$2")
	rest := strings.NewReplacer(root, "ROOT", "/dev/", "DEV/").Replace(body)
	if found := regexp.MustCompile("[^\\w.*-]/[a-z]\\w*/").FindString(rest); found != "" {
		t.Fatalf("%s reaches outside the test directory: %q", name, found)
	}

	var functions strings.Builder
	for _, command := range commands {
		functions.WriteString(command + "() { echo " + command + " \"$@\" >> '" + root + "/commands'; }\n")
	}
	return "#!/bin/sh\n" + functions.String() + body
}

func commandsRun(root string) []string {
	content, _ := os.ReadFile(filepath.Join(root, "commands"))
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func startUSBDevice(t *testing.T, root string) (gadget string) {
	t.Helper()
	gadget = filepath.Join(root, "sys/kernel/config/usb_gadget/g0")
	// configfs creates these by itself.
	for _, directory := range []string{
		"strings", "configs/c.1/strings", "os_desc",
		"functions/rndis.usb0/os_desc/interface.rndis", "functions/ncm.usb0/os_desc/interface.ncm",
		"functions/mass_storage.disk0/lun.0",
	} {
		if err := os.MkdirAll(filepath.Join(gadget, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(root, "etc/profile"), "")
	writeTestFile(t, filepath.Join(root, "proc/cviusb/otg_role"), "")
	writeTestFile(t, filepath.Join(root, "sys/class/cvi-base/base_uid"), "UID: 1_2\n")
	writeTestFile(t, filepath.Join(root, "boot/disable_hid"), "")
	if err := os.MkdirAll(filepath.Join(root, "sys/class/udc"), 0o755); err != nil {
		t.Fatal(err)
	}

	script := filepath.Join(root, "S03usbdev")
	writeTestFile(t, script, deviceScript(t, root, "init.d/S03usbdev", "ifconfig"))
	if output, err := exec.Command("sh", script, "start").CombinedOutput(); err != nil {
		t.Logf("S03usbdev start: %v\n%s", err, output)
	}
	return gadget
}

func TestVirtualNetworkNeedsTheFirewall(t *testing.T) {
	for _, kind := range []string{"rndis", "ncm"} {
		for _, protected := range []bool{true, false} {
			root := t.TempDir()
			// Images have usb.rndis0, and usb.ncm takes precedence over it.
			writeTestFile(t, filepath.Join(root, "boot/usb.rndis0"), "")
			if kind == "ncm" {
				writeTestFile(t, filepath.Join(root, "boot/usb.ncm"), "")
			}
			firewall := "#!/bin/sh\nexit 1\n"
			if protected {
				firewall = "#!/bin/sh\nexit 0\n"
			}
			writeTestFile(t, filepath.Join(root, "kvmapp/system/usb-firewall.sh"), firewall)
			link := filepath.Join("configs/c.1", kind+".usb0")

			gadget := startUSBDevice(t, root)
			if got := exists(filepath.Join(gadget, link)); got != protected {
				t.Fatalf("%s: network offered = %v, firewall in place = %v", kind, got, protected)
			}
			if got := slices.Contains(commandsRun(root), "ifconfig usb0 up"); got != protected {
				t.Fatalf("%s: link is up = %v, firewall in place = %v", kind, got, protected)
			}
			if !protected {
				continue
			}

			// A later start without the rules takes the network away again.
			writeTestFile(t, filepath.Join(root, "kvmapp/system/usb-firewall.sh"), "#!/bin/sh\nexit 1\n")
			startUSBDevice(t, root)
			if exists(filepath.Join(gadget, link)) {
				t.Fatalf("%s: the network is still offered without the firewall", kind)
			}
		}
	}
}

func TestVirtualDiskServesOnlyTheDataPartition(t *testing.T) {
	for _, test := range []struct{ path, want string }{
		{"", "/dev/mmcblk0p3"},
		{"/dev/mmcblk0p3", "/dev/mmcblk0p3"},
		{"ROOT/data/disk.img", "ROOT/data/disk.img"},
		{"ROOT/data/missing.img", ""},
		{"ROOT/data", ""},
		{"ROOT/data/../etc/shadow", ""},
		{"ROOT/data/link.img", ""},
		{"ROOT/etc/shadow", ""},
		{"/dev/mmcblk0p2", ""},
		{"/dev/mmcblk0", ""},
	} {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "data/disk.img"), "")
		writeTestFile(t, filepath.Join(root, "etc/shadow"), "")
		if err := os.Symlink(filepath.Join(root, "etc/shadow"), filepath.Join(root, "data/link.img")); err != nil {
			t.Fatal(err)
		}
		content := strings.ReplaceAll(test.path, "ROOT", root)
		if content != "" {
			content += "\n"
		}
		writeTestFile(t, filepath.Join(root, "boot/usb.disk0"), content)
		medium := filepath.Join(root, "sys/kernel/config/usb_gadget/g0/functions/mass_storage.disk0/lun.0/file")
		writeTestFile(t, medium, "left from before")

		startUSBDevice(t, root)
		got, _ := os.ReadFile(medium)
		if strings.TrimSpace(string(got)) != strings.ReplaceAll(test.want, "ROOT", root) {
			t.Fatalf("usb.disk0 %q serves %q, want %q", test.path, got, test.want)
		}
	}
}

func TestDataPartitionIsCreatedOnce(t *testing.T) {
	const newCard, disk, done = "kvmapp/kvm_new_img", "boot/usb.disk0", "etc/kvm.disk0"

	for _, test := range []struct {
		name    string
		present []string
		want    bool
	}{
		{"new card", []string{newCard}, true},
		{"new card with the virtual disk on", []string{newCard, disk}, true},
		{"virtual disk used for the first time", []string{disk}, true},
		{"device without a data partition", nil, false},
		{"created before", []string{done, newCard, disk}, false},
	} {
		root := t.TempDir()
		for _, name := range test.present {
			writeTestFile(t, filepath.Join(root, name), "")
		}
		writeTestFile(t, filepath.Join(root, "etc/profile"), "")

		body := deviceScript(t, root, "init.d/S01fs", "parted", "resize2fs", "mount", "sleep", "mkfs_exfat")
		script := filepath.Join(root, "S01fs")
		writeTestFile(t, script, strings.ReplaceAll(body, "mkfs.exfat", "mkfs_exfat"))
		if output, err := exec.Command("sh", script, "start").CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", test.name, err, output)
		}

		commands := commandsRun(root)
		created := slices.Index(commands, "parted -s /dev/mmcblk0 mkpart primary 8193MB 100%")
		formatted := slices.Index(commands, "mkfs_exfat /dev/mmcblk0p3")
		if got := created >= 0 && created < formatted; got != test.want || (created >= 0) != (formatted >= 0) {
			t.Fatalf("%s: created = %v, want %v: %q", test.name, got, test.want, commands)
		}
		if test.want && !exists(filepath.Join(root, done)) {
			t.Fatalf("%s: the next start would create it again", test.name)
		}
	}
}

func TestDataPartitionIsMountedForData(t *testing.T) {
	const partition, options = "/dev/mmcblk0p3", "nosuid,nodev,noexec"

	for _, test := range []struct{ disk, readOnly, want string }{
		{"none", "none", options},
		{"", "none", "ro," + options},
		{partition + "\n", "none", "ro," + options},
		{"", "", options},
		{"/data/disk.img\n", "none", options},
	} {
		root := t.TempDir()
		if test.disk != "none" {
			writeTestFile(t, filepath.Join(root, "boot/usb.disk0"), test.disk)
			writeTestFile(t, filepath.Join(root, "etc/kvm.disk0"), "")
		}
		if test.readOnly != "none" {
			writeTestFile(t, filepath.Join(root, "boot/usb.disk0.ro"), test.readOnly)
		}
		writeTestFile(t, filepath.Join(root, "etc/profile"), "")

		body := deviceScript(t, root, "init.d/S01fs", "parted", "resize2fs", "mount")
		body = strings.ReplaceAll(body, "[ -e "+partition+" ]", "true")
		script := filepath.Join(root, "S01fs")
		writeTestFile(t, script, body)
		if output, err := exec.Command("sh", script, "start").CombinedOutput(); err != nil {
			t.Fatalf("S01fs start: %v\n%s", err, output)
		}
		want := "mount -o " + test.want + " " + partition + " " + root + "/data"
		if !slices.Contains(commandsRun(root), want) {
			t.Fatalf("usb.disk0 %q, usb.disk0.ro %q: got %q, want %q", test.disk, test.readOnly, commandsRun(root), want)
		}
	}
}

// fakeTables stands for iptables and ip6tables. It keeps the rules in a file, one
// per line, and fails for the command that BROKEN names.
const fakeTables = `#!/bin/sh
rules=$ROOT/${0##*/}
[ "$BROKEN" != "${0##*/}" ] || exit 1
[ "$1 $2" = "-w 5" ] || exit 2
operation=$3
shift 3
touch "$rules"
case "$operation" in
    -C) grep -qxF -- "$*" "$rules" ;;
    -A) echo "$*" >> "$rules" ;;
    -I) { echo "$*"; cat "$rules"; } > "$rules.new" && mv "$rules.new" "$rules" ;;
    -D) grep -qxF -- "$*" "$rules" || exit 1
        grep -vxF -- "$*" "$rules" > "$rules.new"; mv "$rules.new" "$rules" ;;
    -F) grep -v "^$1 " "$rules" > "$rules.new"; mv "$rules.new" "$rules" ;;
    -N) ;;
    *) exit 2 ;;
esac
`

func TestUSBFirewall(t *testing.T) {
	needsUnprivilegedUser(t)
	const jump = "INPUT -i usb+ -j NANOKVM_USB\n"

	root := t.TempDir()
	for _, name := range []string{"iptables", "ip6tables"} {
		writeTestFile(t, filepath.Join(root, "bin", name), fakeTables)
	}
	writeTestFile(t, filepath.Join(root, "bin/ifconfig"), "#!/bin/sh\necho \"$*\" >> \"$ROOT/ifconfig\"\n")
	for _, name := range []string{"usb0", "eth0"} {
		writeTestFile(t, filepath.Join(root, "sys/class/net", name, "carrier"), "1\n")
	}
	writeTestFile(t, filepath.Join(root, "proc/net/if_inet6"), "")
	writeTestFile(t, filepath.Join(root, "run/usb-firewall.lock"), "")

	run := func(setting, broken string) error {
		if setting != "" {
			writeTestFile(t, filepath.Join(root, "etc/kvm/usb_access"), setting+"\n")
		}
		command := exec.Command("sh", filepath.Join(kvmapp, "system/usb-firewall.sh"), root)
		command.Env = append(os.Environ(), "ROOT="+root, "BROKEN="+broken, "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
		return command.Run()
	}
	rules := func(name string) string {
		content, _ := os.ReadFile(filepath.Join(root, name))
		return string(content)
	}
	blocked := func(name string) bool {
		return strings.HasPrefix(rules(name), jump) && strings.HasSuffix(rules(name), "NANOKVM_USB -j DROP\n")
	}

	// Without a setting, and however often it runs.
	for range 2 {
		if err := run("", ""); err != nil || !blocked("iptables") || !blocked("ip6tables") {
			t.Fatalf("not blocked: %v\n%s\n%s", err, rules("iptables"), rules("ip6tables"))
		}
	}
	if count := strings.Count(rules("iptables"), "\n"); count != 5 {
		t.Fatalf("%d rules after two runs:\n%s", count, rules("iptables"))
	}
	if !strings.Contains(rules("iptables"), "--dport 67 -j ACCEPT") || strings.Contains(rules("ip6tables"), "134") {
		t.Fatal("DHCP does not work, or router advertisements get in")
	}

	if err := run("allow", ""); err != nil || strings.Contains(rules("iptables")+rules("ip6tables"), jump) {
		t.Fatalf("not allowed: %v\n%s\n%s", err, rules("iptables"), rules("ip6tables"))
	}

	for _, broken := range []string{"iptables", "ip6tables"} {
		if err := run("allow", ""); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(filepath.Join(root, "ifconfig"))
		if err := run("block", broken); err == nil || rules("ifconfig") != "usb0 down\n" {
			t.Fatalf("%s fails: err = %v, ifconfig %q", broken, err, rules("ifconfig"))
		}
	}
}

func TestMigrationOfUSBAccess(t *testing.T) {
	const oldUSBScript = "#!/bin/sh\nif [ -e /boot/usb.rndis0 ]; then ifconfig usb0 up; fi\n"
	currentUSBScript, err := os.ReadFile(filepath.Join(kvmapp, "system/init.d/S03usbdev"))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, script string
		carriers     map[string]string
		want         string
	}{
		{"USB is the only network", oldUSBScript, map[string]string{"lo": "1", "usb0": "1", "eth0": "0", "tailscale0": "1"}, usbAccessAllow},
		{"there is another network", oldUSBScript, map[string]string{"lo": "1", "usb0": "1", "wlan0": "1"}, usbAccessBlock},
		{"virtual network is off", oldUSBScript, map[string]string{"lo": "1", "eth0": "0"}, usbAccessBlock},
		{"flashed image", string(currentUSBScript), map[string]string{"lo": "1", "usb0": "1", "eth0": "0"}, usbAccessBlock},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, _, _ := deviceRoot(t, oldSSHScript)
			setting := filepath.Join(root, "etc/kvm/usb_access")
			writeTestFile(t, filepath.Join(root, "etc/init.d/S03usbdev"), test.script)
			for name, carrier := range test.carriers {
				writeTestFile(t, filepath.Join(root, "sys/class/net", name, "carrier"), carrier+"\n")
			}

			migrateAccess(t, root)
			if got, _ := os.ReadFile(setting); string(got) != test.want+"\n" {
				t.Fatalf("usb_access = %q, want %q", got, test.want)
			}

			// A later choice of the owner survives a downgrade and an update.
			changed := usbAccessAllow
			if test.want == usbAccessAllow {
				changed = usbAccessBlock
			}
			writeTestFile(t, setting, changed+"\n")
			writeTestFile(t, filepath.Join(root, "etc/init.d/S03usbdev"), oldUSBScript)
			migrateAccess(t, root)
			if got, _ := os.ReadFile(setting); string(got) != changed+"\n" {
				t.Fatalf("a later update changed usb_access to %q", got)
			}
		})
	}
}
