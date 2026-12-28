package mjpeg

import (
	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const FrameDetectInterval uint8 = 60

func UpdateFrameDetect(c *gin.Context) {
	var req proto.UpdateFrameDetectReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}

	var frame uint8 = 0
	if req.Enabled {
		frame = FrameDetectInterval
	}

	frameDetect.set(frame)

	rsp.OkRsp(c)
	log.Debugf("update frame detect: %t", req.Enabled)
}

func StopFrameDetect(c *gin.Context) {
	var req proto.StopFrameDetectReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}

	frameDetect.pause(frameDetectPause(req.Duration))

	rsp.OkRsp(c)
}
