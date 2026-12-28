package download

import (
	"errors"
	"net"
	"net/netip"
	"testing"
)

func testInterfaces(cidrs ...string) func() ([]net.Addr, error) {
	return func() ([]net.Addr, error) {
		addrs := make([]net.Addr, 0, len(cidrs))
		for _, cidr := range cidrs {
			ip, network, err := net.ParseCIDR(cidr)
			if err != nil {
				return nil, err
			}
			addrs = append(addrs, &net.IPNet{IP: ip, Mask: network.Mask})
		}
		return addrs, nil
	}
}

func TestAddressPolicy(t *testing.T) {
	// A device on a private LAN that also has public addresses, as with IPv6.
	interfaces := testInterfaces(
		"127.0.0.1/8", "::1/128",
		"192.168.1.20/24", "fe80::20/64", "2a00:1450:1::20/64",
		"8.8.4.20/24",
	)

	const (
		public  = iota // allowed always
		private        // allowed only with the opt-in
		never
	)

	tests := []struct {
		addr string
		want int
	}{
		{"1.1.1.1", public},
		{"8.8.8.8", public},
		{"172.32.0.1", public},
		{"100.128.0.1", public},
		{"2606:4700::1111", public},
		{"::ffff:1.1.1.1", public},
		{"64:ff9b::101:101", public},
		{"2002:101:101::1", public},

		{"10.0.0.1", private},
		{"172.16.0.1", private},
		{"172.31.255.255", private},
		{"192.168.1.10", private},
		{"192.168.200.10", private},
		{"100.64.0.1", private},
		{"100.127.255.255", private},
		{"198.18.0.1", private},
		{"fd12:3456::1", private},
		{"fc00::1", private},
		{"::ffff:192.168.1.10", private},
		{"64:ff9b::c0a8:10a", private},
		{"2002:c0a8:10a::1", private},
		// Public addresses on the networks the device is connected to.
		{"8.8.4.21", private},
		{"2a00:1450:1::21", private},
		{"64:ff9b::808:415", private},

		{"0.0.0.0", never},
		{"0.1.2.3", never},
		{"127.0.0.1", never},
		{"127.8.8.8", never},
		{"169.254.169.254", never},
		{"192.0.0.1", never},
		{"192.0.2.1", never},
		{"224.0.0.251", never},
		{"239.255.255.250", never},
		{"240.0.0.1", never},
		{"255.255.255.255", never},
		{"100.100.100.100", never},
		{"::", never},
		{"::1", never},
		{"::7f00:1", never},
		{"::ffff:127.0.0.1", never},
		{"::ffff:0.0.0.0", never},
		{"::ffff:169.254.169.254", never},
		{"::ffff:0:127.0.0.1", never},
		{"64:ff9b::7f00:1", never},
		{"64:ff9b::a9fe:a9fe", never},
		{"64:ff9b:1::7f00:1", never},
		{"2002:7f00:1::1", never},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", never},
		{"100::1", never},
		{"2001:db8::1", never},
		{"fe80::1", never},
		{"fe80::1%eth0", never},
		{"fec0::1", never},
		{"ff02::1", never},
		{"ff0e::1", never},
		{"fd7a:115c:a1e0::53", never},
		// The device's own addresses, in every spelling.
		{"192.168.1.20", never},
		{"::ffff:192.168.1.20", never},
		{"64:ff9b::c0a8:114", never},
		{"2002:c0a8:114::1", never},
		{"8.8.4.20", never},
		{"2a00:1450:1::20", never},
		{"2a00:1450:1::20%eth0", never},
	}

	for _, tt := range tests {
		addr := netip.MustParseAddr(tt.addr)
		for _, allowPrivate := range []bool{false, true} {
			policy := addressPolicy{allowPrivate: allowPrivate, interfaceAddrs: interfaces}
			allowed := tt.want == public || (tt.want == private && allowPrivate)

			err := policy.check(addr)
			if (err == nil) != allowed {
				t.Errorf("check(%s) with allowPrivate=%v = %v, want allowed=%v", tt.addr, allowPrivate, err, allowed)
			}
			if err != nil && !errors.Is(err, errAddressRefused) {
				t.Errorf("check(%s) = %v, does not wrap errAddressRefused", tt.addr, err)
			}
		}
	}
}

func TestAddressPolicyRefusesWhenOwnAddressesAreUnknown(t *testing.T) {
	policy := addressPolicy{
		allowPrivate:   true,
		interfaceAddrs: func() ([]net.Addr, error) { return nil, errors.New("netlink failed") },
	}
	if err := policy.check(netip.MustParseAddr("1.1.1.1")); !errors.Is(err, errAddressRefused) {
		t.Fatalf("check = %v, want errAddressRefused", err)
	}
}
