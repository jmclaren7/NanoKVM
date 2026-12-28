#!/bin/sh
#
# Keep the target machine out of this device over the virtual USB network.
#
# Unless /etc/kvm/usb_access says "allow", the target gets an address on that
# link and can answer connections made from here, and nothing else. The rules
# cover every port and every address of this device: the target can also send
# packets for the address of eth0 over USB.
#
# If the rules cannot be installed, the link goes down and the exit status is 1.
# The caller must not bring it up then.
#
# Usage: usb-firewall.sh [root]    (tests pass a directory in place of /)

root=${1:-}
chain=NANOKVM_USB
# With both functions created, the second one is usb1.
link=usb+

# The kernel tracks connections only while a rule needs it. A connection that the
# target opened before would then look like one opened here, as soon as this side
# sends something on it. This rule accepts and drops nothing.
track() {
    "$1" -w 5 -C INPUT -i "$link" -m conntrack --ctstate NEW 2>/dev/null ||
        "$1" -w 5 -A INPUT -i "$link" -m conntrack --ctstate NEW
}

# block iptables|ip6tables RULE...: drop all but answers and what RULE matches.
block() {
    tables=$1
    shift
    # The jump is added last, so if it is there, the rules behind it are too.
    "$tables" -w 5 -C INPUT -i "$link" -j "$chain" 2>/dev/null && return 0
    "$tables" -w 5 -N "$chain" 2>/dev/null
    "$tables" -w 5 -F "$chain" || return 1
    # The direction ends connections that the target opened earlier.
    for rule in "-m conntrack --ctstate ESTABLISHED,RELATED --ctdir REPLY" "$@"; do
        # shellcheck disable=SC2086 # one argument per word
        "$tables" -w 5 -A "$chain" $rule -j ACCEPT || return 1
    done
    "$tables" -w 5 -A "$chain" -j DROP &&
        "$tables" -w 5 -I INPUT -i "$link" -j "$chain"
}

unblock() {
    for tables in iptables ip6tables; do
        while "$tables" -w 5 -D INPUT -i "$link" -j "$chain" 2>/dev/null; do :; done
        "$tables" -w 5 -C INPUT -i "$link" -j "$chain" 2>/dev/null && return 1
    done
    return 0
}

has_ipv6() {
    [ -e "$root/proc/net/if_inet6" ]
}

# One run at a time. The setting is read under the lock, so the last run always
# applies the last change, also if a USB reset runs this script as well.
exec 9>"$root/run/usb-firewall.lock" || exit 1
flock 9

track iptables
! has_ipv6 || track ip6tables

if [ "$(cat "$root/etc/kvm/usb_access" 2>/dev/null)" = allow ]; then
    unblock
    exit
fi

blocked=1
# DHCP requests. ARP does not pass through these tables.
block iptables "-p udp --dport 67" || blocked=
# IPv6 needs neighbour discovery. Router advertisements stay out: with one, the
# target could make itself the default route of this device.
if has_ipv6; then
    block ip6tables "-p ipv6-icmp --icmpv6-type 135" "-p ipv6-icmp --icmpv6-type 136" || blocked=
fi
[ -z "$blocked" ] || exit 0

for device in "$root"/sys/class/net/usb*; do
    [ -e "$device" ] && ifconfig "${device##*/}" down
done
echo "Cannot block access over the USB network, the link stays down" >&2
exit 1
