package tailscale

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// maxUnpackedBytes bounds what an archive may expand to. The programs of
	// the pinned release take 66 MiB.
	maxUnpackedBytes  = int64(96 << 20)
	maxArchiveEntries = 64
)

// extractBinaries unpacks tailscale and tailscaled from the archive into
// destDir, which must not hold them yet. Nothing else is written, and an
// archive with a link, a device, a duplicate or a path outside root is refused
// as a whole.
func extractBinaries(archivePath, root, destDir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
	}()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("open gzip archive: %w", err)
	}
	defer func() {
		_ = gzipReader.Close()
	}()

	missing := map[string]string{
		root + "/tailscale":  filepath.Join(destDir, "tailscale"),
		root + "/tailscaled": filepath.Join(destDir, "tailscaled"),
	}
	seen := make(map[string]struct{})
	remaining := maxUnpackedBytes

	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}

		name, err := entryName(header, root)
		if err != nil {
			return err
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("duplicate archive entry %q", name)
		}
		seen[name] = struct{}{}
		if len(seen) > maxArchiveEntries {
			return fmt.Errorf("archive has more than %d entries", maxArchiveEntries)
		}

		// Skipping an entry decompresses it too, so every size counts.
		if header.Size < 0 || header.Size > remaining {
			return fmt.Errorf("archive expands to more than %d bytes", maxUnpackedBytes)
		}
		remaining -= header.Size

		target, wanted := missing[name]
		if !wanted || header.Typeflag != tar.TypeReg {
			continue
		}
		if err := writeBinary(target, tarReader, header.Size); err != nil {
			return fmt.Errorf("extract %s: %w", name, err)
		}
		delete(missing, name)
	}

	for name := range missing {
		return fmt.Errorf("archive has no file %s", name)
	}
	return nil
}

// entryName returns the name of an acceptable archive entry: a regular file or
// a directory, at root or below it.
func entryName(header *tar.Header, root string) (string, error) {
	if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
		return "", fmt.Errorf("unsupported type of archive entry %q", header.Name)
	}

	name := strings.TrimSuffix(header.Name, "/")
	if !fs.ValidPath(name) || (name != root && !strings.HasPrefix(name, root+"/")) {
		return "", fmt.Errorf("invalid archive path %q", header.Name)
	}
	return name, nil
}

func writeBinary(target string, source io.Reader, size int64) error {
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
	}()

	if _, err := io.CopyN(out, source, size); err != nil {
		return err
	}
	if err := out.Chmod(0o755); err != nil {
		return err
	}
	// The file is renamed into place next. Without this, a power loss could
	// leave an empty program under the final name.
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}
