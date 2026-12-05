package webhook

import (
	"net"
	"net/netip"
	"testing"
)

func TestIsPublicDestinationIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		want bool
	}{
		{"PublicIPv4", "8.8.8.8", true},
		{"PublicIPv6", "2606:4700:4700::1111", true},

		{"LoopbackIPv4", "127.0.0.1", false},
		{"PrivateIPv4", "192.168.1.10", false},
		{"Private10Range", "10.0.0.1", false},
		{"Private172Range", "172.16.0.1", false},
		{"LinkLocalIPv4", "169.254.1.1", false},
		{"SharedAddressSpace", "100.64.0.1", false},
		{"DocumentationIPv4", "192.0.2.1", false},
		{"BenchmarkIPv4", "198.18.0.1", false},
		{"ReservedIPv4", "240.0.0.1", false},
		{"MulticastIPv4", "224.0.0.1", false},
		{"UnspecifiedIPv4", "0.0.0.0", false},

		{"LoopbackIPv6", "::1", false},
		{"PrivateIPv6", "fd00::1", false},
		{"LinkLocalIPv6", "fe80::1", false},
		{"MulticastIPv6", "ff02::1", false},
		{"DocumentationIPv6", "2001:db8::1", false},

		{"MappedLoopbackIPv4", "::ffff:127.0.0.1", false},
		{"InvalidIP", "invalid", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ip, err := netip.ParseAddr(tt.ip)
			if err != nil {
				if tt.want {
					t.Fatalf("unexpected invalid IP %q: %v", tt.ip, err)
				}

				ip = netip.Addr{}
			}

			got := isPublicDestinationIP(ip)

			if got != tt.want {
				t.Errorf("expected %v, got %v for %s", tt.want, got, tt.ip)
			}
		})
	}
}

func TestValidateDestinationAddresses(t *testing.T) {
	tests := []struct {
		name      string
		addresses []net.IPAddr
		wantErr   bool
	}{
		{
			name: "PublicAddress",
			addresses: []net.IPAddr{
				{IP: net.ParseIP("8.8.8.8")},
			},
		},
		{
			name:    "EmptyAddresses",
			wantErr: true,
		},
		{
			name: "PrivateAddress",
			addresses: []net.IPAddr{
				{IP: net.ParseIP("10.0.0.1")},
			},
			wantErr: true,
		},
		{
			name: "MixedPublicAndPrivateAddresses",
			addresses: []net.IPAddr{
				{IP: net.ParseIP("8.8.8.8")},
				{IP: net.ParseIP("192.168.1.10")},
			},
			wantErr: true,
		},
		{
			name: "AddressWithZone",
			addresses: []net.IPAddr{
				{
					IP:   net.ParseIP("2606:4700:4700::1111"),
					Zone: "eth0",
				},
			},
			wantErr: true,
		},
		{
			name: "InvalidAddress",
			addresses: []net.IPAddr{
				{IP: net.IP{1, 2, 3}},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDestinationAddresses(tt.addresses)

			if (err != nil) != tt.wantErr {
				t.Errorf("expected error: %v, got: %v", tt.wantErr, err)
			}
		})
	}
}
