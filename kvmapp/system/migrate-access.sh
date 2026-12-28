#!/bin/sh
#
# Keep the ways into this device when an update changes the rules for them.
#
# SSH: an older S50sshd starts SSH unless /etc/kvm/ssh_stop exists. The current one
# starts it only if /etc/kvm/ssh_enabled does. The script in /etc/init.d says
# which of the two rules the device follows now, and only the old rule has to be
# translated. So this has to run before the new script is installed. A flashed
# image has the current script already, so SSH is off there.
#
# Running it again after a power cut gives the same result: the two files always
# say the same, whichever script reads them.
#
# USB network: the target machine may no longer open connections over it. The
# exception is a device that has no other network, where somebody may depend on
# it. This is decided once. After that, only the setting in the web UI counts.
#
# HTTPS: a server without a configuration file is new and uses HTTPS. A device that
# was in use before server.yaml existed keeps plain HTTP. The rest of the settings
# in a file this short follow the defaults.
#
# Usage: migrate-access.sh [root]    (tests pass a directory in place of /)

set -eu

root=${1:-}
settings=$root/etc/kvm
installed=$root/etc/init.d

mkdir -p "$settings"

if [ -e "$installed/S50sshd" ] && ! grep -q ssh_enabled "$installed/S50sshd"; then
    if [ -e "$settings/ssh_stop" ]; then
        rm -f "$settings/ssh_enabled"
    else
        touch "$settings/ssh_enabled"
    fi

    if [ ! -e "$settings/server.yaml" ] && [ ! -e "$settings/server.yml" ]; then
        printf 'proto: http\nport:\n    http: 80\n    https: 443\n' > "$settings/.server.yaml.new"
        chmod 600 "$settings/.server.yaml.new"
        sync
        mv -f "$settings/.server.yaml.new" "$settings/server.yaml"
    fi
fi
# Keeps SSH off after a downgrade as well.
[ -e "$settings/ssh_enabled" ] || touch "$settings/ssh_stop"

# An interface that is down has no readable carrier. Tailscale needs another
# interface to work, so it does not count.
only_usb_network() {
    [ -e "$root/sys/class/net/usb0" ] || return 1
    for device in "$root"/sys/class/net/*; do
        case "${device##*/}" in
            lo|usb*|tailscale*) continue ;;
        esac
        [ "$(cat "$device/carrier" 2>/dev/null)" != 1 ] || return 1
    done
}

if [ ! -e "$settings/usb_access" ]; then
    access=block
    if [ -e "$installed/S03usbdev" ] && ! grep -q usb-firewall "$installed/S03usbdev" &&
        only_usb_network; then
        access=allow
    fi
    echo "$access" > "$settings/.usb_access.new"
    sync
    mv -f "$settings/.usb_access.new" "$settings/usb_access"
fi

# The files have to be on disk before the script that needs them.
sync
