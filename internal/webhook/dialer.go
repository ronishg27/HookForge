package webhook

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"time"
)

type ipResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

type networkDialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

type safeDialer struct {
	resolver ipResolver
	dialer   networkDialer
}

func newSafeDialer() *safeDialer {
	return &safeDialer{
		resolver: net.DefaultResolver,
		dialer: &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		},
	}
}

func (d *safeDialer) DialContext(
	ctx context.Context,
	network string,
	address string,
) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("unsupported network %q", network)
	}

	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("parse destination address: %w", err)
	}

	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, fmt.Errorf("invalid destination port")
	}

	if host == "" {
		return nil, fmt.Errorf("destination host is required")
	}

	addresses, err := d.resolve(ctx, host)
	if err != nil {
		return nil, err
	}

	if err := validateDestinationAddresses(addresses); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDestinationRejected, err)
	}

	var dialErrors []error

	for _, address := range addresses {
		ip, ok := netip.AddrFromSlice(address.IP)
		if !ok {
			continue
		}

		ip = ip.Unmap()

		if network == "tcp4" && !ip.Is4() {
			continue
		}

		if network == "tcp6" && !ip.Is6() {
			continue
		}

		target := net.JoinHostPort(ip.String(), port)

		conn, err := d.dialer.DialContext(ctx, network, target)
		if err == nil {
			return conn, nil
		}

		dialErrors = append(dialErrors, err)
	}

	if len(dialErrors) == 0 {
		return nil, fmt.Errorf("no compatible destination addresses")
	}

	return nil, fmt.Errorf(
		"connect to validated destination: %w",
		errors.Join(dialErrors...),
	)
}

func (d *safeDialer) resolve(
	ctx context.Context,
	host string,
) ([]net.IPAddr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []net.IPAddr{
			{
				IP:   net.IP(ip.Unmap().AsSlice()),
				Zone: ip.Zone(),
			},
		}, nil
	}

	addresses, err := d.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve destination hostname: %w", err)
	}

	return addresses, nil
}
