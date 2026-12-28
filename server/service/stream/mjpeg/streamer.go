package mjpeg

import (
	"NanoKVM-Server/common"
	"NanoKVM-Server/service/stream"
	"NanoKVM-Server/service/vm"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

type Streamer struct {
	mutex          sync.Mutex
	clients        map[*viewer]bool
	clientSnapshot atomic.Pointer[[]*viewer]
	running        int32
	viewerVersion  uint64
	run            func()
}

func NewStreamer() *Streamer {
	s := &Streamer{
		clients: make(map[*viewer]bool),
	}
	s.run = s.captureScreen
	s.updateClientSnapshotLocked()

	return s
}

func (s *Streamer) AddClient(c *viewer) {
	s.mutex.Lock()
	s.clients[c] = true
	count := s.updateClientSnapshotLocked()
	s.viewerVersion++
	version := s.viewerVersion
	s.mutex.Unlock()
	vm.UpdateHdmiViewerSnapshot("mjpeg", count, version)

	if atomic.CompareAndSwapInt32(&s.running, 0, 1) {
		go s.run()
		log.Debug("mjpeg stream started")
	}
}

func (s *Streamer) RemoveClient(c *viewer) {
	s.mutex.Lock()
	delete(s.clients, c)
	count := s.updateClientSnapshotLocked()
	s.viewerVersion++
	version := s.viewerVersion
	s.mutex.Unlock()
	vm.UpdateHdmiViewerSnapshot("mjpeg", count, version)

	log.Debugf("mjpeg connection removed, remaining clients: %d", count)
}

func (s *Streamer) updateClientSnapshotLocked() int {
	clients := make([]*viewer, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.clientSnapshot.Store(&clients)

	return len(clients)
}

func (s *Streamer) getClients() []*viewer {
	clients := s.clientSnapshot.Load()
	if clients == nil {
		return nil
	}

	return *clients
}

func (s *Streamer) captureScreen() {
	screen := common.GetScreen()
	common.CheckScreen()

	vision := common.GetKvmVision()
	s.streamFrames(screen, vision.AcquireMjpeg, vision.StopMjpeg)
}

func (s *Streamer) streamFrames(screen *common.Screen, acquire func(uint16, uint16, uint16, uint16) *common.VideoFrame, stop func()) {
	frames := make(chan *common.VideoFrame)
	done := make(chan struct{})
	captureDone := make(chan struct{})
	go func() {
		defer close(captureDone)
		defer stop()
		for {
			select {
			case <-done:
				return
			default:
			}
			frame := acquire(0, 0, screen.Quality, uint16(screen.FPS))
			select {
			case frames <- frame:
				frame.Release()
			case <-done:
				frame.Release()
				return
			}
			if frame.Result < 0 {
				select {
				case <-time.After(time.Second / time.Duration(max(screen.FPS, 1))):
				case <-done:
					return
				}
			}
		}
	}()

	for {
		clients := s.getClients()
		if len(clients) == 0 {
			s.mutex.Lock()
			if len(s.clients) == 0 {
				close(done)
				<-captureDone
				atomic.StoreInt32(&s.running, 0)
				s.mutex.Unlock()
				log.Debug("mjpeg stream stopped due to no clients")
				return
			}
			s.mutex.Unlock()
			continue
		}

		frame := <-frames
		data, result := frame.Data, frame.Result
		stream.UpdateCaptureStatus(stream.CaptureModeMJPEG, result)
		if result < 0 || result == 5 || len(data) == 0 {
			continue
		}

		// The data is a Go copy made for this frame, so it outlives the release.
		for _, client := range clients {
			client.offer(data)
		}

		stream.GetFrameRateCounter().Update()
	}
}
