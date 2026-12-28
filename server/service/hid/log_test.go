package hid

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/inputcontrol"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// captureLog returns everything logged at any level while run executes.
func captureLog(t *testing.T, run func()) string {
	t.Helper()
	var output bytes.Buffer
	level, writer := log.GetLevel(), log.StandardLogger().Out
	log.SetLevel(log.TraceLevel)
	log.SetOutput(&output)
	defer func() {
		log.SetLevel(level)
		log.SetOutput(writer)
	}()
	run()
	return output.String()
}

func TestInputIsNotLogged(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	go func() { _, _ = io.Copy(io.Discard, reader) }()
	h := &Hid{g0: writer, g1: writer, g2: writer}

	output := captureLog(t, func() {
		if err := h.WriteKeyboardReport([]byte{0, 0, 211, 0, 0, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
		if err := h.WriteAbsoluteMouseReport([]byte{0, 211, 0, 211, 0, 0}); err != nil {
			t.Fatal(err)
		}
		for _, reports := range []func(<-chan QueuedReport){
			func(queue <-chan QueuedReport) { h.KeyboardReports(queue) },
			func(queue <-chan QueuedReport) { h.MouseReports(queue) },
		} {
			queue := make(chan QueuedReport, 1)
			queue <- QueuedReport{Data: []byte{211, 211, 211}, Complete: func(bool) {}}
			close(queue)
			reports(queue)
		}
	})
	if strings.Contains(output, "211") {
		t.Fatalf("input reports in the log:\n%s", output)
	}

	gin.SetMode(gin.TestMode)
	service := &Service{
		hid:         h,
		control:     controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff),
		coordinator: &inputcontrol.Coordinator{},
	}
	router := gin.New()
	router.POST("/paste", service.Paste)
	recorder := httptest.NewRecorder()
	output = captureLog(t, func() {
		request := httptest.NewRequest(http.MethodPost, "/paste", strings.NewReader(`{"content":"a\u2603"}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, request)
	})
	if !strings.Contains(recorder.Body.String(), `"code":0`) {
		t.Fatalf("paste failed: %s", recorder.Body.String())
	}
	if strings.Contains(output, "\u2603") || strings.Contains(output, "9731") {
		t.Fatalf("pasted text in the log:\n%s", output)
	}
}
