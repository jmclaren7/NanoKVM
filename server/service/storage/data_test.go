package storage

import (
	"os"
	"strings"
	"testing"
)

// A remount replaces the options of the mount, so the boot script and the server
// have to agree on them.
func TestBootScriptMountsDataWithTheSameOptions(t *testing.T) {
	script, err := os.ReadFile("../../../kvmapp/system/init.d/S01fs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "options="+dataMountOptions+"\n") {
		t.Fatalf("S01fs does not mount /data with %s", dataMountOptions)
	}
}
