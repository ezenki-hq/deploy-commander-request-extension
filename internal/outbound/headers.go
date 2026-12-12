package outbound

import (
	"net/http"
	"strings"
)

var blockedHeaders = map[string]struct{}{
	"host": {}, "connection": {}, "proxy-connection": {}, "proxy-authorization": {},
	"proxy-authenticate": {}, "content-length": {}, "transfer-encoding": {}, "upgrade": {}, "keep-alive": {},
	"te": {}, "trailer": {}, "forwarded": {}, "x-forwarded-for": {},
	"x-forwarded-host": {}, "x-forwarded-proto": {}, "x-real-ip": {},
}

func copyHeaders(headers map[string][]string) (http.Header, error) {
	out := make(http.Header, len(headers))
	for name, values := range headers {
		if !httpgutsValidHeaderName(name) {
			return nil, ErrInvalidRequest
		}
		lower := strings.ToLower(name)
		_, blocked := blockedHeaders[lower]
		if blocked || strings.HasPrefix(lower, "proxy-") || strings.HasPrefix(lower, "x-forwarded-") || lower == "x-original-url" || lower == "x-rewrite-url" {
			return nil, ErrInvalidRequest
		}
		for _, value := range values {
			if strings.ContainsAny(value, "\r\n") {
				return nil, ErrInvalidRequest
			}
			out.Add(name, value)
		}
	}
	return out, nil
}

func httpgutsValidHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)) {
			return false
		}
	}
	return true
}
