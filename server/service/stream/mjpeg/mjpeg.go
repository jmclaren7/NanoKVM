package mjpeg

import (
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var streamer = NewStreamer()

func Connect(c *gin.Context) {
	c.Header("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Pragma", "no-cache")
	c.Header("X-Server-Date", time.Now().Format(time.RFC1123))

	client := newViewer()
	streamer.AddClient(client)
	defer streamer.RemoveClient(client)

	err := client.serve(c.Request.Context(), c.Writer)
	log.Debugf("mjpeg viewer %s disconnected: %s", c.Request.RemoteAddr, err)
}
