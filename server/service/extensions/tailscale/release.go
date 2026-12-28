package tailscale

import "fmt"

// release is one published Tailscale archive together with the values that an
// installer has to find in it.
type release struct {
	version string
	sha256  string // of the archive, in lower-case hex
	size    int64  // of the archive, in bytes
}

// pinnedRelease is the only Tailscale version the device downloads.
//
// To move it, take the riscv64 file from https://pkgs.tailscale.com/stable/,
// compute its SHA-256, compare that with the one published at the same address
// plus ".sha256", and change all three values together. The two programs in it
// have to fit in maxUnpackedBytes.
var pinnedRelease = release{
	version: "1.106.6",
	sha256:  "7412ded7d6a69540fd677395d421c843413c5d1d498005ff07a6608c2057e61a",
	size:    38579604,
}

// name is both the archive's file name without its extension and the directory
// that holds every entry in it.
func (r release) name() string {
	return fmt.Sprintf("tailscale_%s_riscv64", r.version)
}
