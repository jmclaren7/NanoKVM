package vm

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/storage/diskfs"
)

const (
	usbAccessAllow = "allow"
	usbAccessBlock = "block"

	usbInterfacePrefix = "usb"
)

// Variables so that tests do not reach the real files.
var (
	// The firewall script reads this file, also at boot, before the server runs.
	usbAccessFile     = "/etc/kvm/usb_access"
	usbFirewallScript = "/kvmapp/system/usb-firewall.sh"

	usbAccessMutex sync.Mutex
)

// SetUSBAccess decides whether the target machine may open connections to this
// device, such as the web UI and SSH, over the virtual network.
func (s *Service) SetUSBAccess(c *gin.Context) {
	var req proto.SetUSBAccessReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	// The browser would be cut off by its own request, maybe without another
	// way in.
	if !*req.Allow && comesFromUSB(c.Request) {
		rsp.ErrRsp(c, -2, "you are connected over the USB network, open the web UI over another network to block it")
		return
	}

	if err := setUSBAccess(*req.Allow); err != nil {
		log.Errorf("change access over the USB network: %s", err)
		rsp.ErrRsp(c, -3, "operation failed")
		return
	}

	rsp.OkRsp(c)
	log.Infof("access over the USB network allowed: %t", *req.Allow)
}

func usbAccessAllowed() bool {
	content, err := os.ReadFile(usbAccessFile)
	return err == nil && strings.TrimSpace(string(content)) == usbAccessAllow
}

func setUSBAccess(allow bool) error {
	usbAccessMutex.Lock()
	defer usbAccessMutex.Unlock()

	previous := usbAccessAllowed()
	if err := writeUSBAccess(allow); err != nil {
		return err
	}
	if err := applyUSBAccess(); err != nil {
		// The setting must not claim a rule that is not there.
		if restoreErr := writeUSBAccess(previous); restoreErr != nil {
			log.Errorf("restore access over the USB network: %s", restoreErr)
		}
		return err
	}
	return nil
}

func writeUSBAccess(allow bool) error {
	value := usbAccessBlock
	if allow {
		value = usbAccessAllow
	}

	directory := filepath.Dir(usbAccessFile)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".usb_access-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.WriteString(value + "\n")
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(file.Name(), usbAccessFile); err != nil {
		return err
	}
	return diskfs.SyncDir(directory)
}

// applyUSBAccess puts the stored setting into effect.
func applyUSBAccess() error {
	if output, err := exec.Command(usbFirewallScript).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", usbFirewallScript, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// comesFromUSB reports whether the client is on the virtual network.
func comesFromUSB(request *http.Request) bool {
	client, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	if strings.HasPrefix(client.Addr().Zone(), usbInterfacePrefix) {
		return true
	}

	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, device := range interfaces {
		if !strings.HasPrefix(device.Name, usbInterfacePrefix) {
			continue
		}
		addresses, err := device.Addrs()
		if err != nil {
			continue
		}
		if containsAddress(addresses, client.Addr()) {
			return true
		}
	}
	return false
}

func containsAddress(networks []net.Addr, address netip.Addr) bool {
	for _, network := range networks {
		prefix, err := netip.ParsePrefix(network.String())
		// Every link has the IPv6 network fe80::/64. Its zone tells them apart.
		if err != nil || (prefix.Addr().Is6() && prefix.Addr().IsLinkLocalUnicast()) {
			continue
		}
		if prefix.Contains(address.Unmap().WithZone("")) {
			return true
		}
	}
	return false
}
