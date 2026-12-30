package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"NanoKVM-Server/proto"
)

func TestCheckDisk(t *testing.T) {
	noDrive := diskStatus{State: diskStateUnsupported}
	hidOnly := diskStatus{State: diskStateUnsupported, HidOnly: true}
	empty := diskStatus{State: diskStateNone}
	image := diskStatus{State: diskStateImage, Backing: "/data/a.iso"}
	const on, off = true, false

	for _, test := range []struct {
		name       string
		status     diskStatus
		enabled    bool
		medium     string
		mayConnect bool
		want       error
	}{
		{"image, disk off", noDrive, off, proto.MediaTypeImage, true, nil},
		{"image, disk off, no device permission", noDrive, off, proto.MediaTypeImage, false, errStorageDisabled},
		{"partition, disk off", noDrive, off, proto.MediaTypePartition, true, errStorageDisabled},
		{"image instead of an image, disk off", image, off, proto.MediaTypeImage, true, nil},
		{"image instead of an image, disk off, no device permission", image, off, proto.MediaTypeImage, false, errStorageDisabled},
		{"partition instead of an image, disk off", image, off, proto.MediaTypePartition, true, errStorageDisabled},
		{"partition instead of an image, disk off, no device permission", image, off, proto.MediaTypePartition, false, errStorageDisabled},
		{"image, HID-only mode", hidOnly, on, proto.MediaTypeImage, true, errStorageDisabled},
		{"image, disk on", empty, on, proto.MediaTypeImage, false, nil},
		{"partition, disk on", empty, on, proto.MediaTypePartition, false, nil},
		{"partition instead of an image, disk on", image, on, proto.MediaTypePartition, false, nil},
	} {
		if err := checkDisk(test.status, test.enabled, test.medium, test.mayConnect); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, err, test.want)
		}
	}
}

func TestDriveForAnImage(t *testing.T) {
	gadget := t.TempDir()
	function := filepath.Join(gadget, "functions/mass_storage.disk0")
	link := filepath.Join(gadget, "configs/c.1/mass_storage.disk0")
	// configfs makes the files in lun.0 by itself. The data partition is what a
	// virtual disk that was switched off leaves behind.
	for _, directory := range []string{filepath.Dir(link), filepath.Join(function, "lun.0")} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	medium := filepath.Join(function, "lun.0/file")
	if err := os.WriteFile(medium, []byte(partitionDevice+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := addDrive(gadget); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(medium); string(content) != "\n" {
		t.Fatalf("the drive still holds %q", content)
	}
	if target, err := os.Readlink(link); err != nil || target != function {
		t.Fatalf("the drive is not connected: %q, %v", target, err)
	}

	// Taking it away is also the way back after a failure, so nothing may be there.
	for range 2 {
		if err := removeDrive(gadget); err != nil {
			t.Fatal(err)
		}
	}
	if pathExists(link) || !pathExists(function) {
		t.Fatal("the drive is still connected, or its function is gone")
	}
}
