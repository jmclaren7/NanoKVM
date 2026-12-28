package download

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
)

// errAddressRefused is returned for a connection the address policy does not
// allow. The status endpoint names it, so that an owner can tell a refused
// address from a server that is down.
var errAddressRefused = errors.New("address refused")

// addressPolicy decides which addresses an image download may connect to.
//
// The URL comes from any account with the library.write grant, but the request
// is made from this device, which can reach its own services and the management
// network. Only public addresses are allowed, unless the owner opts in to
// private ones in the server configuration. Addresses that can only mean this
// device or its own link stay refused even then.
type addressPolicy struct {
	allowPrivate bool

	// interfaceAddrs lists the addresses of this device; net.InterfaceAddrs
	// outside of tests.
	interfaceAddrs func() ([]net.Addr, error)
}

type addressRange struct {
	prefix netip.Prefix
	what   string
}

// neverAllowed holds what is refused whatever the configuration says. IPv6
// needs few entries, because everything outside globalUnicast and uniqueLocal
// is refused as well: that covers ::, ::1, link-local, multicast and the
// deprecated and discard ranges.
var neverAllowed = []addressRange{
	{netip.MustParsePrefix("0.0.0.0/8"), "an unspecified address"},
	{netip.MustParsePrefix("127.0.0.0/8"), "a loopback address"},
	{netip.MustParsePrefix("169.254.0.0/16"), "a link-local address"},
	{netip.MustParsePrefix("192.0.0.0/24"), "a reserved address"},
	{netip.MustParsePrefix("192.0.2.0/24"), "a documentation address"},
	{netip.MustParsePrefix("198.51.100.0/24"), "a documentation address"},
	{netip.MustParsePrefix("203.0.113.0/24"), "a documentation address"},
	{netip.MustParsePrefix("224.0.0.0/4"), "a multicast address"},
	{netip.MustParsePrefix("240.0.0.0/4"), "a reserved or broadcast address"},
	{netip.MustParsePrefix("2001::/23"), "a reserved address"}, // includes Teredo
	{netip.MustParsePrefix("2001:db8::/32"), "a documentation address"},
	{netip.MustParsePrefix("3fff::/20"), "a documentation address"},

	// tailscaled answers these itself, on this device.
	{netip.MustParsePrefix("100.100.100.100/32"), "a local Tailscale service"},
	{netip.MustParsePrefix("fd7a:115c:a1e0::53/128"), "a local Tailscale service"},
}

// privateRanges is what the configuration can allow. The networks this device
// is connected to are private too, whatever their addresses are.
var privateRanges = []addressRange{
	{netip.MustParsePrefix("10.0.0.0/8"), "a private address"},
	{netip.MustParsePrefix("172.16.0.0/12"), "a private address"},
	{netip.MustParsePrefix("192.168.0.0/16"), "a private address"},
	{netip.MustParsePrefix("100.64.0.0/10"), "a shared address (carrier NAT or Tailscale)"},
	{netip.MustParsePrefix("198.18.0.0/15"), "a benchmarking address"},
	{uniqueLocal, "a unique local address"},
}

var (
	globalUnicast = netip.MustParsePrefix("2000::/3")
	uniqueLocal   = netip.MustParsePrefix("fc00::/7")

	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour = netip.MustParsePrefix("2002::/16")
)

// check returns an error wrapping errAddressRefused unless a download may
// connect to addr. addr has to be the address of the connection itself: a name
// checked before the dial can resolve to something else during it.
func (p addressPolicy) check(addr netip.Addr) error {
	refuse := func(what string) error {
		return fmt.Errorf("%w: %s is %s", errAddressRefused, addr, what)
	}

	// Judge an address that a translator or tunnel turns into IPv4 by the IPv4
	// address it leads to.
	outer := addr.WithZone("").Unmap()
	target := outer
	if v4, ok := embeddedIPv4(outer); ok {
		target = v4
	}

	if what, ok := findRange(neverAllowed, target); ok {
		return refuse(what)
	}
	if target.Is6() && !globalUnicast.Contains(target) && !uniqueLocal.Contains(target) {
		return refuse("not a routable address")
	}

	interfaces, err := p.interfaceAddrs()
	if err != nil {
		return fmt.Errorf("%w: cannot list the addresses of this device: %w", errAddressRefused, err)
	}
	connected := false
	for _, address := range interfaces {
		network, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		own, ok := netip.AddrFromSlice(network.IP)
		if !ok {
			continue
		}
		own = own.Unmap()
		if own == outer || own == target {
			return refuse("an address of this device")
		}
		ones, _ := network.Mask.Size()
		prefix := netip.PrefixFrom(own, ones)
		connected = connected || prefix.Contains(outer) || prefix.Contains(target)
	}

	if p.allowPrivate {
		return nil
	}
	if what, ok := findRange(privateRanges, target); ok {
		return refuse(what)
	}
	if connected {
		return refuse("on a network this device is connected to")
	}
	return nil
}

func findRange(ranges []addressRange, addr netip.Addr) (string, bool) {
	for _, entry := range ranges {
		if entry.prefix.Contains(addr) {
			return entry.what, true
		}
	}
	return "", false
}

// embeddedIPv4 returns the IPv4 address that a NAT64 or 6to4 address leads to.
func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	bytes := addr.As16()
	switch {
	case nat64.Contains(addr):
		return netip.AddrFrom4([4]byte(bytes[12:16])), true
	case sixToFour.Contains(addr):
		return netip.AddrFrom4([4]byte(bytes[2:6])), true
	default:
		return netip.Addr{}, false
	}
}
