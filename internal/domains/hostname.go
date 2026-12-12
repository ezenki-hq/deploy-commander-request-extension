package domains

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"golang.org/x/net/idna"
)

var ErrInvalidHostname = errors.New("invalid domain hostname")

func Normalize(host string) (string, error) {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" || strings.ContainsAny(host, "/:@?#[]") {
		return "", fmt.Errorf("%w", ErrInvalidHostname)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", fmt.Errorf("%w", ErrInvalidHostname)
	}
	name, err := idna.Lookup.ToASCII(strings.ToLower(host))
	if err != nil || len(name) > 253 {
		return "", fmt.Errorf("%w", ErrInvalidHostname)
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("%w", ErrInvalidHostname)
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", fmt.Errorf("%w", ErrInvalidHostname)
			}
		}
	}
	return name, nil
}
