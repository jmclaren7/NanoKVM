package main

import (
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/certificate"
	"NanoKVM-Server/common"
	"NanoKVM-Server/config"
	"NanoKVM-Server/logger"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/router"
	"NanoKVM-Server/service/extensions/tailscale"
	"NanoKVM-Server/service/storage/diskfs"
	"NanoKVM-Server/service/vm"
	"NanoKVM-Server/service/vm/jiggler"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
)

func main() {
	// The 2.4.3 init script starts both daemons concurrently. kvm_system
	// owns migration; the new init script starts us after the required boot.
	for _, marker := range []string{"/kvmapp/kvm_new_app", "/run/nanokvm-hardware-reboot"} {
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			log.Printf("waiting for application migration before starting the server (%s)", marker)
			return
		}
	}
	initialize()
	defer dispose()

	run()
}

func initialize() {
	logger.Init()
	restrictSecretFiles(secretFiles(config.GetInstance()))

	// before the first login, which only knows hashes
	if err := authn.DefaultStore.ConvertLegacyPasswords(); err != nil {
		log.Printf("failed to convert stored passwords: %s", err)
	}

	// apply the saved memory limit
	utils.InitGoMemLimit()

	// init screen parameters
	_ = common.GetScreen()

	// Apply the saved state once; starting the server must not pulse reset.
	var hdmiErr error
	if utils.IsHdmiDisabled() {
		hdmiErr = vm.DisableHdmiCapture()
	} else {
		hdmiErr = vm.EnableHdmiCapture()
	}
	if hdmiErr != nil {
		log.Printf("failed to apply HDMI power preference: %v", hdmiErr)
	}
	vm.SetHdmiViewerCount(0)

	// run mouse jiggler
	jiggler.GetJiggler().Run()

	tailscale.FinishInterruptedUpdate()

	// A medium left mounted by a crash or a restart keeps its loop device
	// busy; nothing can be mounted by this process yet, so whatever is there
	// is stale.
	diskfs.CleanupStale()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	go func() {
		sig := <-sigChan
		log.Printf("\nReceived signal: %v\n", sig)

		dispose()
		os.Exit(0)
	}()
}

func run() {
	conf := config.GetInstance()

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	router.Init(r)

	httpAddr := utils.ListenAddr(conf.Host, strconv.Itoa(conf.Port.Http))
	loopbackHTTPAddr := utils.ListenAddr("127.0.0.1", strconv.Itoa(conf.Port.Http))
	needsLoopbackHTTP := utils.NeedsDedicatedLoopbackListener(conf.Host)

	if conf.Proto == "https" {
		httpsPortStr := strconv.Itoa(conf.Port.Https)
		httpsAddr := utils.ListenAddr(conf.Host, httpsPortStr)

		listener, err := net.Listen("tcp", httpsAddr)
		if err == nil {
			source := certificate.Open(certificate.Files{Crt: conf.Cert.Crt, Key: conf.Cert.Key})
			vm.HTTPSCertificate = source

			go func() {
				if err := middleware.ServeTLS(listener, source.Get, r); err != nil {
					panic("start https server failed")
				}
			}()

			if err := middleware.ListenAndServe(httpAddr, router.PlainHTTP(r, httpsPortStr)); err != nil {
				panic("start http server failed")
			}
			return
		}
		// Another program has the port. Without this the owner could not reach
		// the device at all.
		log.Printf("ERROR: cannot listen on %s for HTTPS, plain HTTP is served instead: %s", httpsAddr, err)
	}

	if needsLoopbackHTTP {
		go func() {
			if err := middleware.ListenAndServe(loopbackHTTPAddr, r); err != nil {
				panic("start loopback http server failed")
			}
		}()
	}

	if err := middleware.ListenAndServe(httpAddr, r); err != nil {
		panic("start http server failed")
	}
}

func dispose() {
	diskfs.CleanupStale()
	common.GetKvmVision().Close()
}
