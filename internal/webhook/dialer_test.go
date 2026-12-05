package webhook

import (
	"context"
	"net"
	"testing"
)

type fakeIPResolver struct {
	addresses []net.IPAddr
	err       error
	calls     int
	lastHost  string
}

func (r *fakeIPResolver) LookupIPAddr(
	_ context.Context,
	host string,
) ([]net.IPAddr, error) {
	r.calls++
	r.lastHost = host
	return r.addresses, r.err
}

type fakeNetworkDialer struct {
	addresses []string
	network   string
	err       error
}

func (d *fakeNetworkDialer) DialContext(
	_ context.Context,
	network string,
	address string,
) (net.Conn, error) {
	d.network = network
	d.addresses = append(d.addresses, address)

	if d.err != nil {
		return nil, d.err
	}

	client, server := net.Pipe()
	_ = server.Close()

	return client, nil
}

func TestSafeDialer_ConnectsToValidatedIP(t *testing.T) {
	resolver := &fakeIPResolver{
		addresses: []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
		},
	}

	dialer := &fakeNetworkDialer{}

	safe := &safeDialer{
		resolver: resolver,
		dialer:   dialer,
	}

	conn, err := safe.DialContext(
		context.Background(),
		"tcp",
		"example.com:443",
	)
	if err != nil {
		t.Fatalf("dial destination: %v", err)
	}
	defer conn.Close()

	if resolver.calls != 1 {
		t.Errorf("expected 1 DNS lookup, got %d", resolver.calls)
	}

	if resolver.lastHost != "example.com" {
		t.Errorf("expected hostname example.com, got %q", resolver.lastHost)
	}

	if len(dialer.addresses) != 1 {
		t.Fatalf("expected 1 connection attempt, got %d", len(dialer.addresses))
	}

	if dialer.addresses[0] != "8.8.8.8:443" {
		t.Errorf("expected direct IP connection, got %q", dialer.addresses[0])
	}
}

func TestSafeDialer_RejectsPrivateAddress(t *testing.T) {
	resolver := &fakeIPResolver{
		addresses: []net.IPAddr{
			{IP: net.ParseIP("192.168.1.10")},
		},
	}

	dialer := &fakeNetworkDialer{}

	safe := &safeDialer{
		resolver: resolver,
		dialer:   dialer,
	}

	_, err := safe.DialContext(
		context.Background(),
		"tcp",
		"example.com:443",
	)

	if err == nil {
		t.Fatal("expected private destination to be rejected")
	}

	if len(dialer.addresses) != 0 {
		t.Errorf("expected no connection attempts, got %v", dialer.addresses)
	}
}

func TestSafeDialer_RejectsMixedDNSResults(t *testing.T) {
	resolver := &fakeIPResolver{
		addresses: []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("10.0.0.1")},
		},
	}

	dialer := &fakeNetworkDialer{}

	safe := &safeDialer{
		resolver: resolver,
		dialer:   dialer,
	}

	_, err := safe.DialContext(
		context.Background(),
		"tcp",
		"example.com:443",
	)

	if err == nil {
		t.Fatal("expected mixed public/private DNS results to be rejected")
	}

	if len(dialer.addresses) != 0 {
		t.Errorf("expected no connection attempts, got %v", dialer.addresses)
	}
}

func TestSafeDialer_IPLiteralSkipsDNS(t *testing.T) {
	resolver := &fakeIPResolver{}
	dialer := &fakeNetworkDialer{}

	safe := &safeDialer{
		resolver: resolver,
		dialer:   dialer,
	}

	conn, err := safe.DialContext(
		context.Background(),
		"tcp",
		"8.8.8.8:443",
	)
	if err != nil {
		t.Fatalf("dial IP literal: %v", err)
	}
	defer conn.Close()

	if resolver.calls != 0 {
		t.Errorf("expected no DNS lookup, got %d", resolver.calls)
	}

	if len(dialer.addresses) != 1 || dialer.addresses[0] != "8.8.8.8:443" {
		t.Errorf("unexpected connection targets: %v", dialer.addresses)
	}
}

func TestSafeDialer_RejectsInvalidAddress(t *testing.T) {
	safe := &safeDialer{
		resolver: &fakeIPResolver{},
		dialer:   &fakeNetworkDialer{},
	}

	_, err := safe.DialContext(
		context.Background(),
		"tcp",
		"invalid-address",
	)

	if err == nil {
		t.Fatal("expected invalid address error")
	}
}
