package tailscale

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

// If an installation fails, the settings page links to the archive for a manual one.
// That must be the version whose hash is recorded here, not the newest one.
func TestManualInstallIsThePinnedVersion(t *testing.T) {
	original := defaultInstaller
	missing := filepath.Join(t.TempDir(), "missing")
	defaultInstaller = &installer{release: pinnedRelease, tailscalePath: missing, tailscaledPath: missing}
	t.Cleanup(func() { defaultInstaller = original })

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	(&Service{}).GetStatus(c)

	var status proto.GetTailscaleStatusRsp
	if err := json.Unmarshal(recorder.Body.Bytes(), &proto.Response{Data: &status}); err != nil {
		t.Fatal(err)
	}
	if status.State != proto.TailscaleNotInstall || status.UpdateVersion != pinnedRelease.version {
		t.Fatalf("status: %+v", status)
	}

	page, err := os.ReadFile("../../../../web/src/pages/desktop/menu/settings/tailscale/install.tsx")
	if err != nil {
		t.Fatal(err)
	}
	if link := DownloadURL + "/" + (release{version: "${version}"}).name() + ".tgz"; !strings.Contains(string(page), link) {
		t.Fatalf("the settings page does not link to %s", link)
	}
}
