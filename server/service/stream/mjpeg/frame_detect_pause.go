package mjpeg

import (
	"NanoKVM-Server/common"
	"sync"
	"time"
)

const (
	defaultFrameDetectPause = 10 * time.Second
	maxFrameDetectPause     = 60 * time.Second
)

// frameDetectControl keeps the frame-detect setting while a pause overrides it.
type frameDetectControl struct {
	mutex    sync.Mutex
	apply    func(uint8)
	interval uint8
	until    time.Time
	timer    *time.Timer
}

// The interval starts as "on" although the capture library starts with frame
// detection off: the web UI only asks for a pause when the user turned the
// setting on, and after a restart the end of that pause is what applies it.
var frameDetect = &frameDetectControl{
	apply:    func(frame uint8) { common.GetKvmVision().SetFrameDetect(frame) },
	interval: FrameDetectInterval,
}

// set applies the user's setting at once, which also ends a pause.
func (f *frameDetectControl) set(interval uint8) {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	f.stopTimerLocked()
	f.interval = interval
	f.apply(interval)
}

// pause turns frame detection off and restores the setting after the duration.
// Overlapping pauses end together with the last one.
func (f *frameDetectControl) pause(duration time.Duration) {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	until := time.Now().Add(duration)
	if f.timer != nil && until.Before(f.until) {
		return
	}

	f.stopTimerLocked()
	f.apply(0)
	f.until = until

	var timer *time.Timer
	timer = time.AfterFunc(duration, func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		// A newer pause or setting replaced this one after its timer fired.
		if f.timer != timer {
			return
		}
		f.timer = nil
		f.apply(f.interval)
	})
	f.timer = timer
}

func (f *frameDetectControl) stopTimerLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
}

func frameDetectPause(seconds int) time.Duration {
	if seconds <= 0 {
		return defaultFrameDetectPause
	}
	// Compared before the conversion, which would overflow for a huge value.
	if seconds > int(maxFrameDetectPause/time.Second) {
		return maxFrameDetectPause
	}
	return time.Duration(seconds) * time.Second
}
