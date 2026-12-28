#!/bin/sh
# Install init scripts from the package: install-init-scripts.sh NAME...
#
# Each script is replaced by a rename, after all copies are on disk. A power cut
# then leaves the old one or the new one. A script cut short could keep /boot
# from being mounted, and the install, which needs /boot, from being repeated.
set -eu

package=/kvmapp/system/init.d
target=/etc/init.d

for name in "$@"; do
    new="$target/.$name.new"
    rm -f "$new"
    if [ -f "$target/$name" ]; then
        # Keep the mode: a script can be disabled by making it non-executable.
        cp -p "$target/$name" "$new"
        cat "$package/$name" > "$new"
    else
        cp "$package/$name" "$new"
        chmod 755 "$new"
    fi
done
sync

for name in "$@"; do
    mv -f "$target/.$name.new" "$target/$name"
done
