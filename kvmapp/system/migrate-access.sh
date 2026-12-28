#!/bin/sh
#
# Keep SSH as it was when an update changes the rule for starting it.
#
# An older S50sshd starts SSH unless /etc/kvm/ssh_stop exists. The current one
# starts it only if /etc/kvm/ssh_enabled does. The script in /etc/init.d says
# which of the two rules the device follows now, and only the old rule has to be
# translated. So this has to run before the new script is installed. A flashed
# image has the current script already, so SSH is off there.
#
# Running it again after a power cut gives the same result: the two files always
# say the same, whichever script reads them.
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
fi
# Keeps SSH off after a downgrade as well.
[ -e "$settings/ssh_enabled" ] || touch "$settings/ssh_stop"

# The files have to be on disk before the script that needs them.
sync
