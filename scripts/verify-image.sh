#!/bin/bash
#
# Check the contents of a NanoKVM SD card image before anyone flashes it.
#
# Usage: scripts/verify-image.sh <image.img> <version>
#
# Mounts the root filesystem read-only through a loop device, so it needs root
# or sudo. Also needs mtools and python3.

set -euo pipefail

IMAGE="${1:-}"
VERSION="${2:-}"

if [ -z "$IMAGE" ] || [ -z "$VERSION" ]; then
    echo "Usage: $0 <image.img> <version>" >&2
    exit 1
fi
if [ ! -f "$IMAGE" ]; then
    echo "[ERROR] no such image: $IMAGE" >&2
    exit 1
fi

SUDO=()
if [ "$(id -u)" -ne 0 ]; then
    SUDO=(sudo)
fi

ROOT=$(mktemp -d)
cleanup() {
    if mountpoint -q "$ROOT"; then
        "${SUDO[@]}" umount "$ROOT"
    fi
    rmdir "$ROOT"
}
trap cleanup EXIT

FAILED=0
check() {
    local description="$1"
    shift
    if "$@"; then
        echo "  ok    $description"
    else
        echo "  FAIL  $description"
        FAILED=1
    fi
}

partition_offset() {
    partx --noheadings --raw --output START --nr "$1" "$IMAGE" \
        | awk '{ print $1 * 512; found = 1 } END { exit !found }'
}

on_boot_partition() {
    MTOOLS_SKIP_CHECK=1 mdir -b -i "$IMAGE@@$BOOT_OFFSET" "::/$1" >/dev/null 2>&1
}

version_matches() {
    [ "$(cat "$ROOT/kvmapp/version")" = "$VERSION" ]
}

has_libraries() {
    compgen -G "$ROOT/kvmapp/server/dl_lib/*.so" >/dev/null
}

# With another S50sshd, the first boot could start SSH before kvm_system installs
# the right one. ssh_stop is for older versions, which start SSH without it.
ssh_is_off() {
    [ ! -e "$ROOT/etc/kvm/ssh_enabled" ] &&
        [ -e "$ROOT/etc/kvm/ssh_stop" ] &&
        cmp "$ROOT/etc/init.d/S50sshd" "$ROOT/kvmapp/system/init.d/S50sshd"
}

# S03usbdev offers the controlled computer a drive or a network card for each of these.
no_usb_extras() {
    ! on_boot_partition usb.disk0 \
        && ! on_boot_partition usb.rndis0 \
        && ! on_boot_partition usb.ncm
}

# At the first start, S01fs creates the data partition without the virtual disk.
creates_data_partition() {
    [ ! -e "$ROOT/etc/kvm.disk0" ] &&
        cmp "$ROOT/etc/init.d/S01fs" "$ROOT/kvmapp/system/init.d/S01fs"
}

usb_link_is_blocked() {
    [ ! -e "$ROOT/etc/kvm/usb_access" ] &&
        [ -x "$ROOT/kvmapp/system/usb-firewall.sh" ] &&
        cmp "$ROOT/etc/init.d/S03usbdev" "$ROOT/kvmapp/system/init.d/S03usbdev"
}

no_root_password() {
    "${SUDO[@]}" grep -q '^root:\*:' "$ROOT/etc/shadow"
}

# The updater's cleanup script is the only file allowed to carry the name.
no_picoclaw() {
    local found
    found=$("${SUDO[@]}" find "$ROOT" -xdev -iname '*picoclaw*' \
        ! -path "$ROOT/kvmapp/system/remove-picoclaw.sh")
    if [ -n "$found" ]; then
        printf '%s\n' "$found" >&2
        return 1
    fi
}

# kvm_system writes no DNS servers of its own, so the base system has to take
# them from DHCP. It stops doing that if the boot partition has a resolv.conf.
dns_from_dhcp() {
    grep -q '^RESOLV_CONF="/etc/resolv.conf"$' \
        "$ROOT/usr/share/udhcpc/default.script" \
        && ! on_boot_partition resolv.conf
}

# Merging strips debug information from the server, whose headers patchelf has
# already rewritten. Some versions of strip then move .dynamic without moving
# the address it is loaded at, and still exit 0. The result crashes on start.
loadable_riscv64() {
    python3 - "$1" <<'PY'
import struct
import sys

with open(sys.argv[1], "rb") as binary:
    data = binary.read()

if data[:6] != b"\x7fELF\x02\x01":
    sys.exit("not a 64-bit little-endian ELF file")
if struct.unpack_from("<H", data, 18)[0] != 243:
    sys.exit("not riscv64")

table = struct.unpack_from("<Q", data, 32)[0]
size, count = struct.unpack_from("<HH", data, 54)
loads, dynamic = [], None
for index in range(count):
    kind, _, offset, address, _, length = struct.unpack_from(
        "<IIQQQQ", data, table + index * size
    )
    if kind == 1:
        loads.append((offset, address, length))
    elif kind == 2:
        dynamic = (offset, address)

if dynamic is None:
    sys.exit("no dynamic segment")
for offset, address, length in loads:
    if address <= dynamic[1] < address + length:
        if dynamic[0] - offset != dynamic[1] - address:
            sys.exit("the dynamic segment is not where the loader will look")
        break
else:
    sys.exit("the dynamic segment is not loaded")
PY
}

echo "[INFO] verifying $(basename "$IMAGE") as version $VERSION"

BOOT_OFFSET=$(partition_offset 1)
ROOT_OFFSET=$(partition_offset 2)
"${SUDO[@]}" mount -t ext4 -o "loop,ro,noload,offset=$ROOT_OFFSET" "$IMAGE" "$ROOT"

check "boot partition: fip.bin"            on_boot_partition fip.bin
check "boot partition: boot.sd"            on_boot_partition boot.sd
check "init: rcS"                          test -f "$ROOT/etc/init.d/rcS"
check "init: S95nanokvm"                   test -x "$ROOT/etc/init.d/S95nanokvm"
check "app: version is $VERSION"           version_matches
check "app: kvm_system"                    loadable_riscv64 "$ROOT/kvmapp/kvm_system/kvm_system"
check "app: NanoKVM-Server"                loadable_riscv64 "$ROOT/kvmapp/server/NanoKVM-Server"
check "app: shared libraries"              has_libraries
check "app: web UI"                        test -f "$ROOT/kvmapp/server/web/index.html"
for firmware in boot.sd soph_mipi_rx.ko lontium_hdmi.ko; do
    check "app: firmware $firmware"        test -s "$ROOT/kvmapp/system/firmware/$firmware"
done
check "app: S16lontium"                    test -x "$ROOT/kvmapp/system/init.d/S16lontium"
# kvm_system installs the firmware and init scripts when it finds this marker.
check "first boot: install scheduled"      test -e "$ROOT/kvmapp/kvm_new_app"
check "first boot: new image marker"       test -e "$ROOT/kvmapp/kvm_new_img"
check "DNS servers come from DHCP"         dns_from_dhcp
check "SSH is off until enabled"           ssh_is_off
check "root has no password"               no_root_password
check "USB network link is blocked"        usb_link_is_blocked
check "only keyboard and mouse over USB"   no_usb_extras
check "first boot: data partition"         creates_data_partition
# The server creates the file with HTTPS on.
check "HTTPS is on"                        test ! -e "$ROOT/etc/kvm/server.yaml"
check "PicoClaw is absent"                 no_picoclaw

if [ "$FAILED" -ne 0 ]; then
    echo "[ERROR] the image failed verification, do not flash it" >&2
    exit 1
fi
echo "[OK] verified $(basename "$IMAGE")"
