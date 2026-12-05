package webhook

import (
	"fmt"
	"net"
	"net/netip"
)

var blockedDestinationPrefixes = []netip.Prefix{
	// IPv4 special-purpose ranges.
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),

	// IPv6 special-purpose ranges.
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fec0::/10"),
}

func validateDestinationAddresses(addresses []net.IPAddr) error {
	if len(addresses) == 0 {
		return fmt.Errorf("destination resolved to no IP addresses")
	}

	for _, address := range addresses {
		if address.Zone != "" {
			return fmt.Errorf("IP address zones are not allowed")
		}

		ip, ok := netip.AddrFromSlice(address.IP)
		if !ok {
			return fmt.Errorf("invalid destination IP address")
		}

		ip = ip.Unmap()

		if !isPublicDestinationIP(ip) {
			return fmt.Errorf("destination IP address is not publicly routable")
		}
	}

	return nil
}

func isPublicDestinationIP(ip netip.Addr) bool {
	if !ip.IsValid() ||
		!ip.IsGlobalUnicast() ||
		ip.IsPrivate() ||
		ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return false
	}

	for _, prefix := range blockedDestinationPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}

	return true
}
