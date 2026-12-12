package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const DefaultTimeout = 9 * time.Second

// Base64 and the signed envelope share Commander's 1 MiB wire limit.
// Request and response bodies travel inside JSON and Commander base64-encodes
// the response envelope. These leave room for both encodings and headers.
const DefaultRequestBodyLimit int64 = 720 << 10
const DefaultResponseBodyLimit int64 = 400 << 10

type Body struct {
	Encoding string `json:"encoding"`
	Data     string `json:"data"`
}
type Request struct {
	URL     string              `json:"url"`
	Method  string              `json:"method"`
	Headers map[string][]string `json:"headers"`
	Body    *Body               `json:"body,omitempty"`
}
type Response struct {
	Status   int                 `json:"status"`
	Headers  map[string][]string `json:"headers"`
	Body     string              `json:"body"`
	Encoding string              `json:"encoding"`
}
type Sender struct {
	Timeout                         time.Duration
	MaxRequestBody, MaxResponseBody int64
	Resolver                        *net.Resolver
	Resolve                         func(context.Context, string) ([]netip.Addr, error)
	DialContext                     func(context.Context, string, string) (net.Conn, error)
	TrustedRoots                    *x509.CertPool
}

type FailureKind string

const (
	FailureInvalid  FailureKind = "invalid_request"
	FailureNetwork  FailureKind = "network_error"
	FailureResponse FailureKind = "response_limit"
)

type Failure struct{ Kind FailureKind }

func (f Failure) Error() string {
	switch f.Kind {
	case FailureInvalid:
		return "invalid HTTP request"
	case FailureNetwork:
		return "HTTP request failed"
	default:
		return "response body exceeds configured limit"
	}
}

func (f Failure) Is(target error) bool {
	other, ok := target.(Failure)
	return ok && f.Kind == other.Kind
}

var (
	ErrInvalidRequest   error = Failure{Kind: FailureInvalid}
	ErrNetwork          error = Failure{Kind: FailureNetwork}
	ErrResponseTooLarge error = Failure{Kind: FailureResponse}
)

func (s Sender) Send(ctx context.Context, input Request) (Response, error) {
	limit := s.MaxRequestBody
	if limit <= 0 {
		limit = DefaultRequestBodyLimit
	} else if limit > DefaultRequestBodyLimit {
		limit = DefaultRequestBodyLimit
	}
	responseLimit := s.MaxResponseBody
	if responseLimit <= 0 {
		responseLimit = DefaultResponseBodyLimit
	} else if responseLimit > DefaultResponseBodyLimit {
		responseLimit = DefaultResponseBodyLimit
	}
	timeout := s.Timeout
	if timeout <= 0 || timeout > DefaultTimeout {
		timeout = DefaultTimeout
	}
	method := strings.ToUpper(input.Method)
	if method == "" || method == http.MethodConnect {
		return Response{}, ErrInvalidRequest
	}
	for _, r := range method {
		if !(r >= 'A' && r <= 'Z' || strings.ContainsRune("!#$%&'*+-.^_`|~", r)) {
			return Response{}, ErrInvalidRequest
		}
	}
	u, host, err := validateURL(input.URL)
	if err != nil {
		return Response{}, ErrInvalidRequest
	}
	var body []byte
	if input.Body != nil {
		if input.Body.Encoding == "base64" {
			body, err = base64.StdEncoding.DecodeString(input.Body.Data)
		} else if input.Body.Encoding == "text" {
			body = []byte(input.Body.Data)
		} else {
			err = ErrInvalidRequest
		}
		if err != nil || int64(len(body)) > limit {
			return Response{}, ErrInvalidRequest
		}
	}
	headers, err := copyHeaders(input.Headers)
	if err != nil {
		return Response{}, ErrInvalidRequest
	}
	resolver := s.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var addresses []netip.Addr
	if s.Resolve != nil {
		addresses, err = s.Resolve(callCtx, host)
	} else {
		addresses, err = resolvePublic(callCtx, resolver, host)
	}
	if err != nil {
		if errors.Is(err, ErrInvalidRequest) {
			return Response{}, ErrInvalidRequest
		}
		return Response{}, ErrNetwork
	}
	if len(addresses) == 0 {
		return Response{}, ErrNetwork
	}
	for _, address := range addresses {
		if address.Zone() != "" || !publicAddress(address) {
			return Response{}, ErrInvalidRequest
		}
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	dial := s.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	transport := &http.Transport{Proxy: nil, ForceAttemptHTTP2: false, TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout, MaxResponseHeaderBytes: 64 << 10, DisableKeepAlives: true, DisableCompression: true, DialContext: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
		var last error
		for _, ip := range addresses {
			c, e := dial(dialCtx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return c, nil
			}
			last = e
		}
		return nil, last
	}}
	if s.TrustedRoots != nil {
		transport.TLSClientConfig = &tls.Config{RootCAs: s.TrustedRoots, MinVersion: tls.VersionTLS12}
	}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(callCtx, method, u.String(), strings.NewReader(string(body)))
	if err != nil {
		return Response{}, ErrInvalidRequest
	}
	req.Header = headers
	req.Close = true
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return Response{}, ErrNetwork
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	if err != nil || int64(len(data)) > responseLimit {
		return Response{}, ErrResponseTooLarge
	}
	return Response{Status: resp.StatusCode, Headers: resp.Header, Body: base64.StdEncoding.EncodeToString(data), Encoding: "base64"}, nil
}
