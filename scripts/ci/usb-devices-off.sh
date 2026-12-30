#!/bin/bash
#
# Switch off the virtual disk and the USB network in an SD card image.
#
# Usage: scripts/ci/usb-devices-off.sh <image.img>
#
# The base system puts a file on the boot partition for each of them. Without
# these, a new device offers the controlled computer only a keyboard and a mouse.
# The owner switches the others on under Settings > Device.
#
# Edits the boot partition in place, so it needs no root and no mount. Needs mtools.

set -euo pipefail

IMAGE="${1:-}"
if [ ! -f "$IMAGE" ]; then
    echo "Usage: $0 <image.img>" >&2
    exit 1
fi

OFFSET=$(partx --noheadings --raw --output START --nr 1 "$IMAGE" \
    | awk '{ print $1 * 512; found = 1 } END { exit !found }')
export MTOOLS_SKIP_CHECK=1

for name in usb.disk0 usb.rndis0; do
    # Fails if the file is missing: then the base system changed, and this needs a look.
    mdel -i "$IMAGE@@$OFFSET" "::/$name"
done
echo "[OK] the virtual disk and the USB network are off"
