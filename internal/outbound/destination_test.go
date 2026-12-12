package outbound

import (
	"context"
	"net/netip"
	"testing"
)

func TestPublicAddressBlocksSensitiveRanges(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "168.63.129.16", "192.0.0.8", "192.0.0.170", "192.0.2.1", "192.88.99.1", "198.18.0.1", "::1", "fc00::1", "fe80::1", "::ffff:127.0.0.1"} {
		if publicAddress(netip.MustParseAddr(raw)) {
			t.Errorf("%s should be blocked", raw)
		}
	}
	for _, raw := range []string{"1.1.1.1", "192.0.0.9", "192.0.0.10", "192.31.196.1", "192.52.193.1", "192.175.48.1", "2606:4700:4700::1111", "2001:1::1", "2001:1::2", "2001:1::3", "2001:3::1", "2001:4:112::1", "2001:20::1", "2001:30::1"} {
		if !publicAddress(netip.MustParseAddr(raw)) {
			t.Errorf("%s should be allowed", raw)
		}
	}
}

func TestResolvePublicRejectsLiteralPrivate(t *testing.T) {
	if _, err := resolvePublic(context.Background(), nil, "127.0.0.1"); err == nil {
		t.Fatal("loopback address accepted")
	}
}

func TestValidateURLPortsAndHostname(t *testing.T) {
	for _, raw := range []string{"https://ExAmPle.com.:8443/a?q=1", "http://example.com:1"} {
		if _, _, err := validateURL(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{"file:///etc/passwd", "http://localhost/", "http://foo.local/", "http://foo.internal/", "https://user:pass@example.com", "http://127.0.0.1/", "http://2130706433/", "http://0177.0.0.1/", "http://0x7f000001/", "http://metadata/", "http://metadata.google.internal/", "http://example.com:0/", "http://example.com:65536/", "http://[fe80::1%25eth0]/"} {
		if _, _, err := validateURL(raw); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
}

func TestPublicAddressBlocksIPv6TranslationAndReservedRanges(t *testing.T) {
	for _, raw := range []string{"64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "100:0:0:1::1", "2001:db8::1", "2002:0808:0808::1", "3fff::1", "5f00::1", "::2"} {
		if publicAddress(netip.MustParseAddr(raw)) {
			t.Errorf("%s should be blocked", raw)
		}
	}
}

func TestPublicAddressExplicitlyBlocksGloballyUnicastNonpublicIPv6Ranges(t *testing.T) {
	for _, raw := range []string{"3fff::1", "5f00::1"} {
		address := netip.MustParseAddr(raw)
		if !address.IsGlobalUnicast() {
			t.Fatalf("%s no longer exercises the explicit IANA nonpublic range check", raw)
		}
		if publicAddress(address) {
			t.Errorf("nonpublic special-purpose address %s was accepted", raw)
		}
	}
}
