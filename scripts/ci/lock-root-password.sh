#!/bin/bash
#
# Remove the root password from an SD card image.
#
# Usage: scripts/ci/lock-root-password.sh <image.img>
#
# The base system sets a password that is publicly known. With "*" in its place
# no password is accepted, while keys still work. The device sets the password
# together with the one of the web account, when the owner changes that.
#
# Edits the root filesystem in place with debugfs, so it needs no root and no
# mount. Needs e2fsprogs.

set -euo pipefail

IMAGE="${1:-}"
if [ ! -f "$IMAGE" ]; then
    echo "Usage: $0 <image.img>" >&2
    exit 1
fi

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

OFFSET=$(partx --noheadings --raw --output START --nr 2 "$IMAGE" \
    | awk '{ print $1 * 512; found = 1 } END { exit !found }')
ROOTFS="$IMAGE?offset=$OFFSET"

# debugfs reports most errors only as text, so every result is read back.
read_shadow() {
    rm -f "$1"
    debugfs -R "dump /etc/shadow $1" "$ROOTFS" 2>&1 | tail -n +2 >&2
    [ -s "$1" ] || { echo "[ERROR] cannot read /etc/shadow from the image" >&2; exit 1; }
}

read_shadow "$WORK/shadow"
sed 's/^root:[^:]*:/root:*:/' "$WORK/shadow" > "$WORK/locked"
if ! grep -q '^root:\*:' "$WORK/locked"; then
    echo "[ERROR] no root entry in /etc/shadow" >&2
    exit 1
fi

debugfs -w -f - "$ROOTFS" >/dev/null <<EOF
rm /etc/shadow
write $WORK/locked /etc/shadow
set_inode_field /etc/shadow mode 0100600
set_inode_field /etc/shadow uid 0
set_inode_field /etc/shadow gid 0
EOF

read_shadow "$WORK/check"
if ! cmp "$WORK/locked" "$WORK/check"; then
    echo "[ERROR] /etc/shadow was not replaced" >&2
    exit 1
fi
echo "[OK] the image has no root password"
