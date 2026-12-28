package vm

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	BootHostnameFile = "/boot/hostname"
	EtcHostname      = "/etc/hostname"
	EtcHosts         = "/etc/hosts"

	// ownHostsAddress starts the line in /etc/hosts that names the device
	// itself. The base system is built with it.
	ownHostsAddress = "127.0.1.1"
)

type hostnameFiles struct {
	boot  string
	etc   string
	hosts string
}

var (
	// hostnamePattern matches one RFC 1123 label.
	hostnamePattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

	systemHostname = hostnameFiles{boot: BootHostnameFile, etc: EtcHostname, hosts: EtcHosts}
	hostnameMutex  sync.Mutex

	// applyHostname renames the running system. Tests replace it.
	applyHostname = func(path string) error {
		return exec.Command("hostname", "-F", path).Run()
	}
)

func (s *Service) SetHostname(c *gin.Context) {
	var req proto.SetHostnameReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	if !hostnamePattern.MatchString(req.Hostname) {
		rsp.ErrRsp(c, -1, "invalid hostname")
		return
	}

	hostnameMutex.Lock()
	defer hostnameMutex.Unlock()

	if err := systemHostname.set(req.Hostname); err != nil {
		log.Errorf("failed to set hostname: %s", err)
		rsp.ErrRsp(c, -2, "failed to write data")
		return
	}

	rsp.OkRsp(c)
	log.Debugf("set Hostname: %s", req.Hostname)

	_ = applyHostname(systemHostname.etc)
}

func (s *Service) GetHostname(c *gin.Context) {
	var rsp proto.Response

	data, err := os.ReadFile(EtcHostname)
	if err != nil {
		rsp.ErrRsp(c, -1, "read Hostname failed")
		return
	}

	rsp.OkRspWithData(c, &proto.GetHostnameRsp{
		Hostname: strings.Replace(string(data), "\n", "", -1),
	})
	log.Debugf("get Hostname successful")
}

// set stores a validated hostname. The boot script S10uuid applies the name in
// /boot, so that file comes first: the next boot completes an interrupted change.
func (f hostnameFiles) set(hostname string) error {
	oldHostname, err := os.ReadFile(f.etc)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	hosts, err := os.ReadFile(f.hosts)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := replaceFile(f.boot, hostname); err != nil {
		return err
	}

	newHosts := updateHosts(string(hosts), strings.TrimSpace(string(oldHostname)), hostname)
	if newHosts != string(hosts) {
		if err := replaceFile(f.hosts, newHosts); err != nil {
			return err
		}
	}

	return replaceFile(f.etc, hostname)
}

// updateHosts replaces oldName with newName on the device's own line and adds
// that line if it is missing. Every other line stays as it is. update_hosts()
// in S10uuid follows the same rules.
func updateHosts(hosts string, oldName string, newName string) string {
	lines := strings.Split(hosts, "\n")
	found := false

	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != ownHostsAddress {
			continue
		}

		changed := false
		for j := 1; j < len(fields) && !strings.HasPrefix(fields[j], "#"); j++ {
			if fields[j] == oldName {
				fields[j] = newName
				changed = true
			}
			if fields[j] == newName {
				found = true
			}
		}
		if changed {
			lines[i] = strings.Join(fields, "\t")
		}
	}

	hosts = strings.Join(lines, "\n")
	if found {
		return hosts
	}
	if hosts != "" && !strings.HasSuffix(hosts, "\n") {
		hosts += "\n"
	}
	return hosts + ownHostsAddress + "\t" + newName + "\n"
}

// replaceFile swaps in the new content in one step and keeps the file's mode.
func replaceFile(path string, content string) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".hostname-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	_, err = tmp.WriteString(content)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
