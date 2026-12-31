package mcpservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/inputcontrol"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

func useTestActivity(t *testing.T) *bytes.Buffer {
	t.Helper()
	activities, refused = activityLog{}, refusals{}
	output := &bytes.Buffer{}
	previous := log.StandardLogger().Out
	log.SetOutput(output)
	t.Cleanup(func() {
		log.SetOutput(previous)
		activities, refused = activityLog{}, refusals{}
	})
	return output
}

func TestActivityLog(t *testing.T) {
	var recorded activityLog
	start := time.Unix(1000, 0)
	for i := 0; i < 5; i++ {
		recorded.add(Activity{Time: start.Add(time.Duration(i) * time.Second), Client: "192.0.2.1", Key: "a", Tool: "shot", Result: resultOK})
	}
	recorded.add(Activity{Time: start, Client: "192.0.2.1", Key: "a", Tool: "shot", Result: resultFailed})
	got := recorded.latest()
	if len(got) != 2 || got[0].Result != resultFailed || got[1].Count != 5 || !got[1].Time.Equal(start.Add(4*time.Second)) {
		t.Fatalf("activities: %+v", got)
	}

	for i := 0; i < 2*maxActivities; i++ {
		recorded.add(Activity{Key: fmt.Sprint(i)})
	}
	got = recorded.latest()
	if len(got) != maxActivities || got[0].Key != fmt.Sprint(2*maxActivities-1) || got[maxActivities-1].Key != fmt.Sprint(maxActivities) {
		t.Fatalf("%d activities, from %q to %q", len(got), got[len(got)-1].Key, got[0].Key)
	}
}

func TestRefusals(t *testing.T) {
	var counted refusals
	now := time.Unix(1000, 0)
	for i := 1; i <= maxRefusals; i++ {
		if count, wait := counted.add("192.0.2.1", now); count != i || wait != 0 {
			t.Fatalf("attempt %d: %d, %s", i, count, wait)
		}
	}
	if count, wait := counted.add("192.0.2.1", now.Add(20*time.Second)); count != maxRefusals+1 || wait != 40*time.Second {
		t.Fatalf("one too many: %d, %s", count, wait)
	}
	if count, wait := counted.add("192.0.2.2", now); count != 1 || wait != 0 {
		t.Fatalf("another address: %d, %s", count, wait)
	}
	if count, wait := counted.add("192.0.2.1", now.Add(refusalWindow)); count != 1 || wait != 0 {
		t.Fatalf("next minute: %d, %s", count, wait)
	}

	// Many addresses neither take up memory nor fill the log.
	for i := 0; i < 2*maxRefusalSources; i++ {
		counted.add(fmt.Sprintf("2001:db8::%x", i), now.Add(refusalWindow))
	}
	if len(counted.sources) != maxRefusalSources {
		t.Fatalf("%d addresses are kept", len(counted.sources))
	}
	if count, wait := counted.add("198.51.100.1", now.Add(refusalWindow)); count <= maxRefusals+1 || wait == 0 {
		t.Fatalf("a new address while the table is full: %d, %s", count, wait)
	}
	if count, _ := counted.add("198.51.100.1", now.Add(2*refusalWindow)); count != 1 {
		t.Fatalf("a minute later: %d", count)
	}
}

// mcpDevice is the MCP endpoint as the router sets it up, with a recorded HID.
type mcpDevice struct {
	server  *httptest.Server
	control *controlmode.Manager
	hid     *recordingHID
	log     *bytes.Buffer
}

func newMCPDevice(t *testing.T) *mcpDevice {
	t.Helper()
	useTestConfig(t)
	device := &mcpDevice{
		control: controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeMCP),
		hid:     &recordingHID{},
		log:     useTestActivity(t),
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := newMCPHandler(device.control, &inputcontrol.Coordinator{}, newRemoteWithHID(device.hid), nil)
	router.Any("/api/mcp", APIKeyMiddleware(device.control), gin.WrapH(handler))
	device.server = httptest.NewServer(router)
	t.Cleanup(device.server.Close)
	return device
}

func (d *mcpDevice) call(t *testing.T, token, tool, arguments string) (int, string) {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, arguments)
	request, err := http.NewRequest(http.MethodPost, d.server.URL+"/api/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var answer json.RawMessage
	_ = json.NewDecoder(response.Body).Decode(&answer)
	return response.StatusCode, string(answer)
}

func TestToolCallsAreRecorded(t *testing.T) {
	device := newMCPDevice(t)
	laptop, _ := newTestKey(t, "Laptop")
	agent, _ := newTestKey(t, "Agent")

	if code, answer := device.call(t, laptop, typeTextToolName, `{"text":"hunter2","delayMs":0}`); code != http.StatusOK || !strings.Contains(answer, `"typed":7`) {
		t.Fatalf("typing: %d %s", code, answer)
	}
	device.call(t, agent, moveMouseToolName, `{"mode":"relative","deltaX":5}`)
	device.call(t, agent, moveMouseToolName, `{"mode":"relative","deltaX":5}`)
	device.call(t, agent, screenshotToolName, `{}`)
	device.call(t, agent, "rm\n-rf", `{}`)
	device.call(t, "wrong", screenshotToolName, `{}`)

	want := []Activity{
		{Count: 1, Result: resultRefused},
		{Count: 1, Key: "Agent", Tool: "unknown tool", Result: resultFailed},
		{Count: 1, Key: "Agent", Tool: screenshotToolName, Result: resultFailed},
		{Count: 2, Key: "Agent", Tool: moveMouseToolName, Result: resultOK},
		{Count: 1, Key: "Laptop", Tool: typeTextToolName, Result: resultOK},
	}
	got := activities.latest()
	if len(got) != len(want) {
		t.Fatalf("activities: %+v", got)
	}
	for i := range got {
		if got[i].Time.IsZero() || got[i].Client != "127.0.0.1" {
			t.Errorf("activity %d: %+v", i, got[i])
		}
		got[i].Time, got[i].Client = time.Time{}, ""
		if got[i] != want[i] {
			t.Errorf("activity %d: %+v, want %+v", i, got[i], want[i])
		}
	}

	output := device.log.String()
	for _, text := range []string{"cube_type_text from 127.0.0.1", "Laptop", "refused a request from 127.0.0.1"} {
		if !strings.Contains(output, text) {
			t.Errorf("%q is not in the log:\n%s", text, output)
		}
	}
	for _, text := range []string{"hunter2", laptop, agent, "-rf"} {
		if strings.Contains(output, text) {
			t.Errorf("%q must not be in the log:\n%s", text, output)
		}
	}
}

func TestRevokingAKeyStopsItsToolCall(t *testing.T) {
	device := newMCPDevice(t)
	laptop, laptopKey := newTestKey(t, "Laptop")
	_, otherKey := newTestKey(t, "Other")
	started := make(chan struct{}, 1)
	device.hid.onWrite = func(write int) {
		if write == 1 {
			started <- struct{}{}
		}
	}
	revoke := func(id string) {
		if _, err := removeKeys(func(key Key) (bool, error) { return key.ID == id, nil }); err != nil {
			t.Error(err)
		}
	}

	answers := make(chan string, 1)
	go func() {
		_, answer := device.call(t, laptop, typeTextToolName, `{"text":"`+strings.Repeat("a", 20)+`","delayMs":1000}`)
		answers <- answer
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the tool did not start")
	}

	revoke(otherKey.ID)
	select {
	case answer := <-answers:
		t.Fatalf("revoking another key ended the call: %s", answer)
	case <-time.After(100 * time.Millisecond):
	}
	revoke(laptopKey.ID)
	select {
	case answer := <-answers:
		if !strings.Contains(answer, errKeyRevoked.Error()) {
			t.Fatalf("answer: %s", answer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the call went on after its key was revoked")
	}
	if last := device.hid.keyboard[len(device.hid.keyboard)-1]; string(last) != string(keyUpReport) {
		t.Fatalf("a key is still held: %v", last)
	}
	if len(calls.running) != 0 {
		t.Fatalf("%d calls are still registered", len(calls.running))
	}
}
