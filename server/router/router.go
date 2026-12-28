package router

import (
	"fmt"
	"os"
	"path/filepath"

	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/auth"
	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/ws"
	"NanoKVM-Server/webcache"

	"github.com/gin-gonic/contrib/static"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

func Init(r *gin.Engine) {
	r.Use(middleware.SecurityHeaders(config.GetInstance().Security.FrameAncestors))
	r.Use(middleware.LimitBody(bodyLimits))
	web(r)
	server(r)
	log.Debugf("router init done")
}

func web(r *gin.Engine) {
	execPath, err := os.Executable()
	if err != nil {
		panic("invalid executable path")
	}

	execDir := filepath.Dir(execPath)
	webPath := fmt.Sprintf("%s/web", execDir)

	r.Use(webcache.Headers(webPath))
	r.Use(static.Serve("/", newWebRoot(webPath)))
}

func server(r *gin.Engine) {
	control := controlmode.GetManager()

	auth.SessionNotifier = ws.GetManager().NotifyUser

	r.Use(middleware.RejectCrossOrigin())

	authRouter(r)
	applicationRouter(r)
	vmRouter(r)
	streamRouter(r)
	storageRouter(r)
	networkRouter(r)
	hidRouter(r)
	mcpRouter(r, control)
	wsRouter(r)
	downloadRouter(r)
	extensionsRouter(r)
}
