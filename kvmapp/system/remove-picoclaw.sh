#!/bin/sh
# Remove what PicoClaw, the on-device AI agent earlier builds could install,
# left on this device. kvm_system runs this once after each package install.

running() {
    pidof picoclaw >/dev/null 2>&1
}

if running; then
    killall picoclaw 2>/dev/null
    remaining=10
    while running && [ "$remaining" -gt 0 ]; do
        sleep 1
        remaining=$((remaining - 1))
    done
    running && killall -KILL picoclaw 2>/dev/null
fi

# /root/.picoclaw holds the model API keys, chat history and screenshots.
# /root/old is the updater's copy of the previous application.
rm -rf \
    /usr/bin/picoclaw \
    /usr/bin/picoclaw.tmp \
    /root/.picoclaw \
    /root/.picoclaw-cache \
    /etc/kvm/picoclaw-runtime.json \
    /etc/kvm/.picoclaw_internal_token \
    /etc/init.d/S96picoclaw \
    /tmp/picoclaw.log \
    /kvmapp/picoclaw \
    /kvmapp/system/init.d/S96picoclaw \
    /root/old/picoclaw \
    /root/old/system/init.d/S96picoclaw
