package mjpeg

import (
	"math"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type frameDetectRecorder struct {
	mutex  sync.Mutex
	values []uint8
}

func (r *frameDetectRecorder) apply(value uint8) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.values = append(r.values, value)
}

func (r *frameDetectRecorder) last() uint8 {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return r.values[len(r.values)-1]
}

func newFrameDetect(interval uint8) (*frameDetectControl, *frameDetectRecorder) {
	recorder := &frameDetectRecorder{}
	return &frameDetectControl{apply: recorder.apply, interval: interval}, recorder
}

func (f *frameDetectControl) waitResumed(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mutex.Lock()
		paused := f.timer != nil
		f.mutex.Unlock()
		if !paused {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("frame detect pause did not end")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFrameDetectPauseRestoresSetting(t *testing.T) {
	for _, interval := range []uint8{0, FrameDetectInterval} {
		control, recorder := newFrameDetect(interval)
		control.set(interval)
		control.pause(20 * time.Millisecond)
		if got := recorder.last(); got != 0 {
			t.Fatalf("interval during the pause = %d, want 0", got)
		}
		control.waitResumed(t)
		if got := recorder.last(); got != interval {
			t.Fatalf("interval after the pause = %d, want %d", got, interval)
		}
	}
}

func TestFrameDetectSettingEndsPause(t *testing.T) {
	control, recorder := newFrameDetect(FrameDetectInterval)
	control.pause(30 * time.Millisecond)
	control.set(0)
	time.Sleep(60 * time.Millisecond)
	if got := recorder.last(); got != 0 {
		t.Fatalf("interval = %d, want the setting made during the pause", got)
	}
}

func TestFrameDetectShorterPauseDoesNotCutLongerOne(t *testing.T) {
	control, recorder := newFrameDetect(FrameDetectInterval)
	control.pause(300 * time.Millisecond)
	control.pause(10 * time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	if got := recorder.last(); got != 0 {
		t.Fatalf("interval = %d while the longer pause is running, want 0", got)
	}
	control.waitResumed(t)
	if got := recorder.last(); got != FrameDetectInterval {
		t.Fatalf("interval after the pause = %d, want %d", got, FrameDetectInterval)
	}
}

func TestFrameDetectPauseIsClamped(t *testing.T) {
	tests := []struct {
		seconds int
		want    time.Duration
	}{
		{math.MinInt, defaultFrameDetectPause},
		{0, defaultFrameDetectPause},
		{1, time.Second},
		{60, maxFrameDetectPause},
		{61, maxFrameDetectPause},
		{math.MaxInt, maxFrameDetectPause},
	}
	for _, test := range tests {
		if got := frameDetectPause(test.seconds); got != test.want {
			t.Errorf("frameDetectPause(%d) = %s, want %s", test.seconds, got, test.want)
		}
	}
}

func TestStopFrameDetectDoesNotHoldTheRequest(t *testing.T) {
	previous := frameDetect
	control, _ := newFrameDetect(FrameDetectInterval)
	frameDetect = control
	defer func() {
		control.set(0)
		frameDetect = previous
	}()

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"duration":30}`))
	context.Request.Header.Set("Content-Type", "application/json")

	done := make(chan struct{})
	go func() {
		defer close(done)
		StopFrameDetect(context)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("request is held for the length of the pause")
	}

	control.mutex.Lock()
	defer control.mutex.Unlock()
	if left := time.Until(control.until); control.timer == nil || left < 20*time.Second || left > 30*time.Second {
		t.Fatalf("pause ends in %s, want 30s", left)
	}
}
