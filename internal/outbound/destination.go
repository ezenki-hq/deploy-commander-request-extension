package outbound

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

func validateURL(raw string) (*url.URL, string, error) {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return nil, "", fmt.Errorf("invalid destination URL")
	}
	if port := u.Port(); port != "" {
		parsedPort, parseErr := strconv.Atoi(port)
		if parseErr != nil || parsedPort < 1 || parsedPort > 65535 {
			return nil, "", fmt.Errorf("invalid destination port")
		}
		for _, r := range port {
			if r < '0' || r > '9' {
				return nil, "", fmt.Errorf("invalid destination port")
			}
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || !publicAddress(ip) {
			return nil, "", fmt.Errorf("destination address is not public")
		}
		return u, ip.String(), nil
	}
	host, err = idna.Lookup.ToASCII(host)
	if err != nil || len(host) > 253 {
		return nil, "", fmt.Errorf("invalid destination hostname")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return nil, "", fmt.Errorf("invalid destination hostname")
		}
	}
	if legacyIPv4Name(host) {
		return nil, "", fmt.Errorf("nonstandard numeric IP destinations are not allowed")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || host == "metadata" {
		return nil, "", fmt.Errorf("destination hostname is not public")
	}
	u.Host = net.JoinHostPort(host, u.Port())
	if u.Port() == "" {
		u.Host = host
	}
	return u, host, nil
}

func legacyIPv4Name(host string) bool {
	labels := strings.Split(host, ".")
	if len(labels) > 4 {
		return false
	}
	for _, label := range labels {
		if label == "" {
			return false
		}
		if _, err := strconv.ParseUint(label, 10, 32); err == nil {
			continue
		}
		if !(strings.HasPrefix(label, "0x") || strings.HasPrefix(label, "0X")) {
			return false
		}
		if _, err := strconv.ParseUint(label[2:], 16, 32); err != nil {
			return false
		}
	}
	return true
}

func resolvePublic(ctx context.Context, resolver *net.Resolver, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if publicAddress(ip) {
			return []netip.Addr{ip}, nil
		}
		return nil, ErrInvalidRequest
	}
	addresses, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addresses) == 0 {
		return nil, ErrNetwork
	}
	for _, addr := range addresses {
		if !publicAddress(addr) {
			return nil, ErrInvalidRequest
		}
	}
	return addresses, nil
}

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.Is4() {
		protocolAssignments := netip.MustParsePrefix("192.0.0.0/24")
		if protocolAssignments.Contains(ip) && ip != netip.MustParseAddr("192.0.0.9") && ip != netip.MustParseAddr("192.0.0.10") {
			return false
		}
		blocked := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("168.63.129.16/32"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4")}
		for _, p := range blocked {
			if p.Contains(ip) {
				return false
			}
		}
		return true
	}
	protocolAssignments := netip.MustParsePrefix("2001::/23")
	if protocolAssignments.Contains(ip) {
		globallyReachable := []netip.Prefix{netip.MustParsePrefix("2001:1::1/128"), netip.MustParsePrefix("2001:1::2/128"), netip.MustParsePrefix("2001:1::3/128"), netip.MustParsePrefix("2001:3::/32"), netip.MustParsePrefix("2001:4:112::/48"), netip.MustParsePrefix("2001:20::/28"), netip.MustParsePrefix("2001:30::/28")}
		for _, prefix := range globallyReachable {
			if prefix.Contains(ip) {
				return true
			}
		}
		return false
	}
	blocked := []netip.Prefix{netip.MustParsePrefix("::/96"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64"), netip.MustParsePrefix("100:0:0:1::/64"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"), netip.MustParsePrefix("5f00::/16"), netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("fe80::/10"), netip.MustParsePrefix("ff00::/8")}
	for _, p := range blocked {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
