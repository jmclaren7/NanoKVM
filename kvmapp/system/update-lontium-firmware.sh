#!/bin/sh
set -eu

cd /kvmapp/system/firmware
boot=/boot/boot.sd
modules=/mnt/system/ko
uenv=/boot/uEnv.txt
uenv_mark='# NanoKVM boot image update'

exec 8>/run/nanokvm-firmware.lock
flock -n 8
mountpoint -q /boot || { echo "/boot is not mounted" >&2; exit 1; }

# U-Boot reads uEnv.txt at every start. This one replaces the stock "sdboot" command:
# if boot.sd is missing or damaged, U-Boot starts the new image from the root
# partition. The NUL at the end is how U-Boot finds the end of the text.
fallback_env() {
    # shellcheck disable=SC2016 # U-Boot expands these variables.
    printf '%s\n%s%s%s\n\0' "$uenv_mark" \
        'sdboot=setenv bootargs ${reserved_mem} ${root} ${mtdparts} console=$consoledev,$baudrate $othbootargs;mmc dev ${sddev};' \
        'fatload mmc ${sddev} ${uImage_addr} boot.sd && bootm ${uImage_addr}#config-sg2002_licheervnano_sd;' \
        'ext4load mmc ${sddev}:2 ${uImage_addr} /kvmapp/system/firmware/boot.sd && bootm ${uImage_addr}#config-sg2002_licheervnano_sd'
}

foreign_uenv() {
    [ -s "$uenv" ] && ! grep -qxF "$uenv_mark" "$uenv"
}

# After a power cut the device may need the file that is there, so an intact one is kept.
write_uenv() {
    foreign_uenv || fallback_env | cmp -s - "$uenv" || fallback_env | dd of="$uenv" conv=fsync
}

# U-Boot does not read the ext4 journal, and after a sync the new image can still be
# found only through it. Freezing the root partition for a moment empties the journal.
settle_root() (
    trap '' HUP INT TERM
    sync
    fsfreeze --freeze / && { fsfreeze --unfreeze / || fsfreeze --unfreeze /; }
)

# boot.sd is overwritten in place. Deleting it first could lose its space for good, and
# the 16 MiB boot partition of older images has room for one image only. With "sync",
# Linux writes the FAT before the directory entry that depends on it. That is too slow
# for a boot.sd that does not exist yet.
write_boot() {
    mount -o remount,sync /boot && write_uenv &&
        { [ -s "$boot" ] || mount -o remount,async /boot; } &&
        dd if=boot.sd of="$boot" bs=64k conv=notrunc,fsync &&
        truncate -s "$(wc -c < boot.sd)" "$boot" && sync &&
        # Compare with what is on the card, not with the page cache.
        echo 3 > /proc/sys/vm/drop_caches && cmp boot.sd "$boot"
}

# Linux makes the partition read-only when it finds a file without its clusters, as an
# interrupted write can leave it. After a new mount the file can be removed.
write_boot_again() {
    device=$(sed -n 's|^\([^ ]*\) /boot .*|\1|p' /proc/mounts)
    umount /boot && mount -t vfat "$device" /boot && rm -f "$boot" && write_boot
}

replace_boot() {
    settle_root || echo "Could not empty the journal of the root partition" >&2
    ! foreign_uenv || echo "$uenv is in use: do not cut the power now" >&2
    write_boot || write_boot_again || write_boot_again
}

changed=
for dest in "$boot" "$modules/soph_mipi_rx.ko" "$modules/lontium_hdmi.ko"; do
    name=${dest##*/}
    [ -f "$name" ] && [ -s "$name" ] || { echo "Missing or empty firmware: $name" >&2; exit 1; }
    cmp -s "$name" "$dest" && continue
    if [ "$dest" != "$boot" ]; then
        install -m 644 "$name" "$dest.new"
    fi
    changed="$changed $dest"
done

# A retry must still reboot if the previous run stopped after the last write.
[ -z "$changed" ] || touch /run/nanokvm-hardware-reboot
for dest in $changed; do
    if [ "$dest" = "$boot" ]; then
        replace_boot
    else
        mv -f "$dest.new" "$dest"
    fi
done
# boot.sd is complete, so the fallback is not needed. An earlier run may have left it.
foreign_uenv || rm -f "$uenv"
sync
