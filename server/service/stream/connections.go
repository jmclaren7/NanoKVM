package stream

import "NanoKVM-Server/middleware"

const (
	maxConnectionsPerUser = 8
	maxConnections        = 16
)

// Connections counts the H.264 websockets, direct and WebRTC signaling
// together: each one can hold megabytes of queued video.
var Connections = middleware.NewConnectionLimiter("stream", maxConnectionsPerUser, maxConnections)
