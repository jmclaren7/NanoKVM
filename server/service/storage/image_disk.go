package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
)

// While the virtual disk is off, the target machine has no drive at all. Mounting
// an image then connects a drive for that image only, and ejecting it takes the
// drive away again. The setting stays off throughout: it would hand the target
// machine the whole data partition, now or at the next start.

// virtualDiskMarker exists while the virtual disk is switched on.
const virtualDiskMarker = "/boot/usb.disk0"

func virtualDiskEnabled() bool {
	_, err := os.Stat(virtualDiskMarker)
	return !errors.Is(err, fs.ErrNotExist)
}

// mayConnectDisk reports whether this request may give the target machine a drive
// while the virtual disk is off. That is a device setting, so attaching media is
// not enough for it.
func mayConnectDisk(c *gin.Context) bool {
	principal, ok := middleware.CurrentPrincipal(c)
	return ok && principal.Has(authn.PermDevice)
}

// checkDisk decides whether a medium may be attached. While the virtual disk is off,
// that does not depend on a drive being there: it can be the one of a mounted image,
// which must not become a way to the data partition.
func checkDisk(status diskStatus, enabled bool, mediaType string, mayConnect bool) error {
	if enabled && status.State != diskStateUnsupported {
		return nil
	}
	if status.HidOnly || mediaType == proto.MediaTypePartition || !mayConnect {
		return errStorageDisabled
	}
	return nil
}

// connectDisk adds an empty drive and leaves the gadget unbound, so the target
// machine sees it only when attach binds the gadget with the image in it.
func connectDisk() error {
	if err := releaseUDC(); err != nil {
		return err
	}
	return addDrive(gadgetRoot)
}

// disconnectDisk takes the drive away again.
func disconnectDisk() error {
	if err := releaseUDC(); err != nil {
		return err
	}
	// The keyboard and the mouse have to come back either way.
	return errors.Join(removeDrive(gadgetRoot), rebindUDC())
}

// releaseUDC unbinds the gadget, which may already be unbound.
func releaseUDC() error {
	if err := unbindUDC(); err != nil && !errors.Is(err, syscall.ENODEV) {
		return err
	}
	return nil
}

func addDrive(gadget string) error {
	function := filepath.Join(gadget, "functions/mass_storage.disk0")
	if err := os.Mkdir(function, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("add drive: %w", err)
	}
	// A virtual disk that was switched off leaves its function behind, with the
	// data partition still in it.
	if err := writeLunAttr(filepath.Join(function, "lun.0/file"), "\n"); err != nil {
		return fmt.Errorf("empty drive: %w", err)
	}
	if err := writeLunAttr(filepath.Join(function, "lun.0/removable"), boolAttr(true)); err != nil {
		return fmt.Errorf("make drive removable: %w", err)
	}
	if err := os.Symlink(function, filepath.Join(gadget, "configs/c.1/mass_storage.disk0")); err != nil {
		return fmt.Errorf("connect drive: %w", err)
	}
	return nil
}

func removeDrive(gadget string) error {
	err := os.Remove(filepath.Join(gadget, "configs/c.1/mass_storage.disk0"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("disconnect drive: %w", err)
	}
	return nil
}
