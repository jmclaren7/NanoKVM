package vm

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/certificate"
	"NanoKVM-Server/config"
	"NanoKVM-Server/proto"
)

var (
	// HTTPSCertificate is the certificate of the running listener. It is nil
	// while the server uses plain HTTP, and does not change afterwards.
	HTTPSCertificate *certificate.Source

	// tlsMutex keeps changes of the certificate and of the protocol apart.
	tlsMutex sync.Mutex

	// restartService ends this process. Tests replace it.
	restartService = func() error {
		return exec.Command("/etc/init.d/S95nanokvm", "restart").Run()
	}
	// The response has to be out before the restart.
	restartDelay = time.Second
)

func (s *Service) GetTls(c *gin.Context) {
	var rsp proto.Response

	data := &proto.GetTlsRsp{Enabled: HTTPSCertificate != nil}
	if data.Enabled {
		if leaf := HTTPSCertificate.Leaf(); leaf != nil {
			names := append([]string{}, leaf.DNSNames...)
			for _, ip := range leaf.IPAddresses {
				names = append(names, ip.String())
			}
			data.Certificate = &proto.TlsCertificate{
				MadeByDevice: certificate.MadeByDevice(leaf),
				Names:        names,
				NotAfter:     leaf.NotAfter.Unix(),
				Fingerprint:  certificate.Fingerprint(leaf),
			}
		}
	}
	rsp.OkRspWithData(c, data)
}

func (s *Service) SetTls(c *gin.Context) {
	var req proto.SetTlsReq
	var rsp proto.Response

	err := proto.ParseFormRequest(c, &req)
	if err != nil {
		rsp.ErrRsp(c, -1, fmt.Sprintf("invalid arguments: %s", err))
		return
	}

	tlsMutex.Lock()
	defer tlsMutex.Unlock()

	if req.Enabled {
		err = enableTls(localAddress(c))
	} else {
		err = disableTls()
	}

	if err != nil {
		log.Errorf("failed to set TLS: %s", err)
		rsp.ErrRsp(c, -2, "operation failed")
		return
	}

	rsp.OkRsp(c)
	restart()
}

// UploadCertificate stores a certificate of the owner and uses it.
func (s *Service) UploadCertificate(c *gin.Context) {
	var req proto.UploadCertificateReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	tlsMutex.Lock()
	defer tlsMutex.Unlock()

	err := certificate.StoreOwner(req.Certificate, req.Key)
	if errors.Is(err, certificate.ErrRefused) {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	if err == nil {
		err = config.SetCertificate(certificate.Owner.Crt, certificate.Owner.Key)
	}
	if err != nil {
		log.Errorf("failed to store the certificate: %s", err)
		rsp.ErrRsp(c, -3, "operation failed")
		return
	}

	rsp.OkRsp(c)
	log.Info("stored a certificate for HTTPS")
	restart()
}

// RenewCertificate makes a certificate for the names and addresses the device
// has now, and uses it in place of any other.
func (s *Service) RenewCertificate(c *gin.Context) {
	var rsp proto.Response

	tlsMutex.Lock()
	defer tlsMutex.Unlock()

	err := certificate.Renew(localAddress(c))
	if err == nil {
		err = config.SetCertificate(certificate.Device.Crt, certificate.Device.Key)
	}
	if err != nil {
		log.Errorf("failed to renew the certificate: %s", err)
		rsp.ErrRsp(c, -1, "operation failed")
		return
	}
	if err = certificate.RemoveOwner(); err != nil {
		log.Errorf("failed to delete the unused certificate: %s", err)
	}

	rsp.OkRsp(c)
	restart()
}

func enableTls(local net.Addr) error {
	configured := config.GetInstance().Cert
	files, err := certificate.ForEnabling(certificate.Files{Crt: configured.Crt, Key: configured.Key}, local)
	if err != nil {
		return err
	}

	return config.EnableTLS(files.Crt, files.Key)
}

func disableTls() error {
	return config.DisableTLS()
}

func localAddress(c *gin.Context) net.Addr {
	local, _ := c.Request.Context().Value(http.LocalAddrContextKey).(net.Addr)
	return local
}

func restart() {
	go func() {
		time.Sleep(restartDelay)
		if err := restartService(); err != nil {
			log.Errorf("failed to restart the server: %s", err)
		}
	}()
}
