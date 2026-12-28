package jiggler

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/hid"
	"NanoKVM-Server/service/inputcontrol"
)

const (
	Interval = 15 * time.Second

	modeRelative = "relative"
	modeAbsolute = "absolute"
)

var (
	ConfigFile = "/etc/kvm/mouse-jiggler"

	jiggler Jiggler
	once    sync.Once
)

type Jiggler struct {
	// configMutex keeps the saved setting and the state in step. It is separate
	// from mutex because every input report calls Update, which must not wait
	// for a file.
	configMutex sync.Mutex

	mutex       sync.Mutex // guards the fields below
	enabled     bool
	running     bool
	mode        string
	lastUpdated time.Time
}

func GetJiggler() *Jiggler {
	once.Do(func() {
		jiggler = Jiggler{
			mutex:       sync.Mutex{},
			enabled:     false,
			running:     false,
			mode:        modeRelative,
			lastUpdated: time.Now(),
		}

		content, err := os.ReadFile(ConfigFile)
		if err != nil {
			return
		}

		if strings.TrimSpace(string(content)) == modeAbsolute {
			jiggler.mode = modeAbsolute
		}

		jiggler.enabled = true
	})

	return &jiggler
}

func (j *Jiggler) Enable(mode string) error {
	if mode != modeAbsolute {
		mode = modeRelative
	}

	j.configMutex.Lock()
	defer j.configMutex.Unlock()

	err := os.WriteFile(ConfigFile, []byte(mode), 0644)
	if err != nil {
		return err
	}

	j.setState(true, mode)
	j.Run()

	return nil
}

func (j *Jiggler) Disable() error {
	j.configMutex.Lock()
	defer j.configMutex.Unlock()

	if err := os.Remove(ConfigFile); err != nil {
		return err
	}

	j.setState(false, modeRelative)

	return nil
}

func (j *Jiggler) setState(enabled bool, mode string) {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	j.enabled = enabled
	j.mode = mode
}

func (j *Jiggler) Run() {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	if !j.enabled || j.running {
		return
	}

	j.running = true
	j.lastUpdated = time.Now()

	go func() {
		ticker := time.NewTicker(Interval)
		defer ticker.Stop()

		for range ticker.C {
			mode, due, running := j.tick()
			if !running {
				return
			}

			if due {
				move(mode)
				j.Update()
			}
		}
	}()
}

// tick tells the background loop what to do next: whether it is still wanted,
// and whether the pointer has been idle long enough to move it.
func (j *Jiggler) tick() (mode string, due bool, running bool) {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	if !j.enabled {
		j.running = false
	}

	return j.mode, time.Since(j.lastUpdated) > Interval, j.running
}

func (j *Jiggler) Update() {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	if j.running {
		j.lastUpdated = time.Now()
	}
}

func (j *Jiggler) IsEnabled() bool {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	return j.enabled
}

func (j *Jiggler) GetMode() string {
	j.mutex.Lock()
	defer j.mutex.Unlock()

	return j.mode
}

func move(mode string) {
	_, releaseMode, err := controlmode.GetManager().AcquireStable()
	if err != nil {
		return
	}
	defer releaseMode()

	ctx, release, err := inputcontrol.GetCoordinator().BeginBackground(context.Background())
	if err != nil {
		return
	}
	defer release()

	h := hid.GetHid()

	if mode == modeAbsolute {
		if err := h.WriteAbsoluteMouseReport([]byte{0x00, 0x00, 0x3f, 0x00, 0x3f, 0x00}); err != nil {
			return
		}
		defer func() {
			_ = h.WriteAbsoluteMouseReport([]byte{0x00, 0xff, 0x3f, 0xff, 0x3f, 0x00})
		}()
		_ = waitMove(ctx, 100*time.Millisecond)
	} else {
		if err := h.WriteRelativeMouseReport([]byte{0x00, 0xa, 0xa, 0x00}); err != nil {
			return
		}
		defer func() {
			_ = h.WriteRelativeMouseReport([]byte{0x00, 0xf6, 0xf6, 0x00})
		}()
		_ = waitMove(ctx, 100*time.Millisecond)
	}
}

func waitMove(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
