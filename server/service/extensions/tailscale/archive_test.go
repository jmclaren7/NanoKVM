package tailscale

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const testRoot = "tailscale_1.2.3_riscv64"

type testEntry struct {
	name string
	typ  byte
	link string
	body string
	size int64 // overrides len(body); the archive is then cut off after body
}

func validEntries() []testEntry {
	return []testEntry{
		{name: testRoot + "/", typ: tar.TypeDir},
		{name: testRoot + "/tailscaled", typ: tar.TypeReg, body: "daemon"},
		{name: testRoot + "/tailscale", typ: tar.TypeReg, body: "client"},
		{name: testRoot + "/systemd/", typ: tar.TypeDir},
		{name: testRoot + "/systemd/tailscaled.service", typ: tar.TypeReg, body: "unit"},
	}
}

func buildArchive(t *testing.T, entries []testEntry) []byte {
	t.Helper()

	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		size := int64(len(entry.body))
		if entry.size != 0 {
			size = entry.size
		}
		header := &tar.Header{Name: entry.name, Typeflag: entry.typ, Linkname: entry.link, Size: size, Mode: 0o4777}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
		if entry.size != 0 {
			break
		}
	}
	if err := tarWriter.Close(); err != nil && !strings.Contains(err.Error(), "missed writing") {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// extract runs extractBinaries on content in a directory of its own and
// returns the directory that holds destDir, so that escapes can be seen.
func extract(t *testing.T, content []byte) (string, error) {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "archive.tgz")
	if err := os.WriteFile(archivePath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	destDir := filepath.Join(parent, "dest")
	if err := os.Mkdir(destDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return parent, extractBinaries(archivePath, testRoot, destDir)
}

func listFiles(t *testing.T, dir string) string {
	t.Helper()

	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			name, _ := filepath.Rel(dir, path)
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(files, " ")
}

func TestExtractBinariesWritesOnlyTheTwoPrograms(t *testing.T) {
	parent, err := extract(t, buildArchive(t, validEntries()))
	if err != nil {
		t.Fatal(err)
	}

	if files := listFiles(t, parent); files != "dest/tailscale dest/tailscaled" {
		t.Fatalf("unexpected files: %s", files)
	}
	for name, body := range map[string]string{"tailscale": "client", "tailscaled": "daemon"} {
		path := filepath.Join(parent, "dest", name)
		if content, err := os.ReadFile(path); err != nil || string(content) != body {
			t.Fatalf("%s holds %q, %v", name, content, err)
		}
		// The archive's own mode bits, setuid here, are not taken over.
		if info, err := os.Stat(path); err != nil || info.Mode() != 0o755 {
			t.Fatalf("%s has mode %v, %v", name, info.Mode(), err)
		}
	}
}

func TestExtractBinariesRefusesUnsafeArchives(t *testing.T) {
	tooMany := validEntries()
	for i := range maxArchiveEntries {
		tooMany = append(tooMany, testEntry{name: testRoot + "/" + strconv.Itoa(i), typ: tar.TypeDir})
	}

	// Each entry comes after a complete, valid archive, so that nothing but the
	// entry itself can be the reason for the refusal.
	extra := func(entry testEntry) []testEntry {
		return append(validEntries(), entry)
	}
	tests := []struct {
		name    string
		entries []testEntry
		want    string
	}{
		{"absolute path", extra(testEntry{name: "/etc/passwd", typ: tar.TypeReg, body: "x"}), "invalid archive path"},
		{"parent path", extra(testEntry{name: "../escape", typ: tar.TypeReg, body: "x"}), "invalid archive path"},
		{"parent path below root", extra(testEntry{name: testRoot + "/../../escape", typ: tar.TypeReg, body: "x"}), "invalid archive path"},
		{"other root", extra(testEntry{name: testRoot + "x/tailscale", typ: tar.TypeReg, body: "x"}), "invalid archive path"},
		{"symlink", extra(testEntry{name: testRoot + "/link", typ: tar.TypeSymlink, link: "/etc"}), "unsupported type"},
		{"hard link", extra(testEntry{name: testRoot + "/link", typ: tar.TypeLink, link: testRoot + "/tailscale"}), "unsupported type"},
		{"device", extra(testEntry{name: testRoot + "/null", typ: tar.TypeChar}), "unsupported type"},
		{"fifo", extra(testEntry{name: testRoot + "/fifo", typ: tar.TypeFifo}), "unsupported type"},
		{"duplicate program", extra(testEntry{name: testRoot + "/tailscale", typ: tar.TypeReg, body: "x"}), "duplicate"},
		{"duplicate other file", extra(testEntry{name: testRoot + "/systemd/tailscaled.service", typ: tar.TypeReg, body: "x"}), "duplicate"},
		{"too many entries", tooMany, "more than"},
		{"oversized program", []testEntry{{name: testRoot + "/tailscale", typ: tar.TypeReg, size: maxUnpackedBytes + 1}}, "expands to more"},
		{"oversized other file", extra(testEntry{name: testRoot + "/big", typ: tar.TypeReg, size: maxUnpackedBytes}), "expands to more"},
		{"program is a symlink", []testEntry{{name: testRoot + "/tailscale", typ: tar.TypeSymlink, link: "/bin/sh"}}, "unsupported type"},
		{"program is a directory", []testEntry{
			{name: testRoot + "/tailscale/", typ: tar.TypeDir},
			{name: testRoot + "/tailscaled", typ: tar.TypeReg, body: "daemon"},
		}, "has no file"},
		{"program is missing", validEntries()[:2], "has no file"},
		{"empty archive", nil, "has no file"},
		{"cut off inside a program", []testEntry{{name: testRoot + "/tailscale", typ: tar.TypeReg, body: "client", size: 4096}}, "unexpected EOF"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parent, err := extract(t, buildArchive(t, test.entries))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got error %v, want %q", err, test.want)
			}
			for _, file := range strings.Fields(listFiles(t, parent)) {
				if file != "dest/tailscale" && file != "dest/tailscaled" {
					t.Fatalf("unexpected file %s", file)
				}
			}
		})
	}
}

func TestExtractBinariesDoesNotFollowAnExistingLink(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "archive.tgz")
	if err := os.WriteFile(archivePath, buildArchive(t, validEntries()), 0o600); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	destDir := t.TempDir()
	if err := os.Symlink(victim, filepath.Join(destDir, "tailscaled")); err != nil {
		t.Fatal(err)
	}

	if err := extractBinaries(archivePath, testRoot, destDir); err == nil {
		t.Fatal("an existing link was accepted")
	}
	if _, err := os.Lstat(victim); !os.IsNotExist(err) {
		t.Fatalf("the link was followed: %v", err)
	}
}

func TestExtractBinariesRefusesTruncatedGzip(t *testing.T) {
	content := buildArchive(t, validEntries())
	for _, length := range []int{0, 5, len(content) / 2} {
		if _, err := extract(t, content[:length]); err == nil {
			t.Fatalf("an archive cut to %d of %d bytes was accepted", length, len(content))
		}
	}
}
