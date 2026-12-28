package ws

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/hid"
	"NanoKVM-Server/service/inputcontrol"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
)

func TestConsoleInputIsNotLogged(t *testing.T) {
	var output bytes.Buffer
	level, writer := log.GetLevel(), log.StandardLogger().Out
	log.SetLevel(log.TraceLevel)
	log.SetOutput(&output)
	defer func() {
		log.SetLevel(level)
		log.SetOutput(writer)
	}()

	control := controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff)
	manual := inputcontrol.NewManualSession(control, &inputcontrol.Coordinator{})
	defer manual.Close()

	done := make(chan struct{})
	keyboard := make(chan hid.QueuedReport, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade websocket: %v", err)
			return
		}
		defer conn.Close()
		_ = (&Client{ws: conn, manual: manual, keyboard: keyboard}).Read()
	}))
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range [][]byte{
		{KeyboardEvent, 0, 0, 211, 0, 0, 0, 0, 0},
		{KeyboardEvent, 211, 211},
		{MouseEvent, 211, 211},
	} {
		if err = conn.WriteMessage(websocket.BinaryMessage, message); err != nil {
			t.Fatal(err)
		}
	}
	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	<-done
	conn.Close()

	select {
	case report := <-keyboard:
		report.Complete(true)
	default:
		t.Fatal("keyboard report did not arrive")
	}
	if strings.Contains(output.String(), "211") {
		t.Fatalf("console input in the log:\n%s", output.String())
	}
}
