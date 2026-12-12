package outbound

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBinaryBodyBase64RoundTrip(t *testing.T) {
	want := []byte{0, 1, 255}
	encoded := base64.StdEncoding.EncodeToString(want)
	got, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || string(got) != string(want) {
		t.Fatalf("binary body did not round trip: %v", err)
	}
}

func TestSenderRejectsOversizedBodyBeforeResolving(t *testing.T) {
	resolved := false
	sender := Sender{MaxRequestBody: 2, Resolve: func(context.Context, string) ([]netip.Addr, error) { resolved = true; return nil, nil }}
	_, err := sender.Send(context.Background(), Request{URL: "https://example.com/", Method: "POST", Body: &Body{Encoding: "text", Data: "three"}})
	if err == nil || resolved {
		t.Fatalf("oversized request err=%v resolved=%v", err, resolved)
	}
}

func TestSenderRejectsRoutingAndConnectionHeaders(t *testing.T) {
	for _, name := range []string{"Host", "Proxy-Authorization", "Proxy-Anything", "X-Forwarded-Host", "X-Forwarded-Port", "Connection", "Content-Length", "Transfer-Encoding", "Upgrade", "X-Original-URL"} {
		if _, err := copyHeaders(map[string][]string{name: {"attacker"}}); err == nil {
			t.Errorf("header %q accepted", name)
		}
	}
}

func TestSenderPreservesCompressedResponseBytes(t *testing.T) {
	var encoded bytes.Buffer
	writer := gzip.NewWriter(&encoded)
	_, _ = writer.Write([]byte("compressed body"))
	_ = writer.Close()
	payload := append([]byte(nil), encoded.Bytes()...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"})
	if err != nil || response.Headers["Content-Encoding"][0] != "gzip" || response.Body != base64.StdEncoding.EncodeToString(payload) {
		t.Fatalf("compressed response changed: %#v %v", response, err)
	}
}

func TestSenderEnforcesResponseLimitAndDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("four")) }))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{MaxResponseBody: 3, Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	if _, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"}); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("oversized response err=%v", err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	}))
	defer slow.Close()
	address = strings.TrimPrefix(slow.URL, "http://")
	sender.Timeout = time.Millisecond
	if _, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"}); !errors.Is(err, ErrNetwork) {
		t.Fatalf("deadline err=%v", err)
	}
}

func TestSenderRevalidatesInjectedResolverAddresses(t *testing.T) {
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	if _, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("private resolver answer err=%v", err)
	}
}

func TestSenderAcceptsExactRequestAndResponseBodyBoundaries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "abc" {
			t.Errorf("request body=%q err=%v", body, err)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{MaxRequestBody: 3, MaxResponseBody: 2, Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "POST", Body: &Body{Encoding: "text", Data: "abc"}})
	if err != nil || response.Body != base64.StdEncoding.EncodeToString([]byte("ok")) {
		t.Fatalf("boundary response=%#v err=%v", response, err)
	}
}

func TestSenderRejectsMixedPublicAndPrivateDNSResults(t *testing.T) {
	dialed := false
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("10.0.0.1")}, nil
	}, DialContext: func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return nil, errors.New("should not dial")
	}}
	if _, err := sender.Send(context.Background(), Request{URL: "https://example.com/", Method: "GET"}); !errors.Is(err, ErrInvalidRequest) || dialed {
		t.Fatalf("mixed DNS result err=%v dialed=%v", err, dialed)
	}
}

func TestSenderMakesOneHTTPAttempt(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"})
	if err != nil || response.Status != http.StatusBadGateway || requests.Load() != 1 {
		t.Fatalf("response=%#v attempts=%d err=%v", response, requests.Load(), err)
	}
}

func TestSenderDialsValidatedNumericAddressAndIgnoresProxyEnvironment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com:8088" {
			t.Errorf("Host=%q", r.Host)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	dialedAddress := ""
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, target string) (net.Conn, error) {
		dialedAddress = target
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com:8088/a%2Fb?q=a%2Fb", Method: "GET"})
	if err != nil || response.Status != http.StatusNoContent || dialedAddress != "1.1.1.1:8088" {
		t.Fatalf("response=%#v dial=%q err=%v", response, dialedAddress, err)
	}
}

func TestSenderAllowsTraceMethod(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodTrace {
			t.Errorf("method=%q", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: http.MethodTrace})
	if err != nil || response.Status != http.StatusNoContent {
		t.Fatalf("response=%#v err=%v", response, err)
	}
}

func TestSenderReturnsRedirectWithoutFollowingIt(t *testing.T) {
	followed := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { followed = true; w.WriteHeader(http.StatusOK) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com/", Method: "GET"})
	if err != nil || response.Status != http.StatusFound || followed {
		t.Fatalf("response=%#v followed=%v err=%v", response, followed, err)
	}
}

func TestSenderRejectsInvalidTLSCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "https://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	if _, err := sender.Send(context.Background(), Request{URL: "https://example.com/", Method: "GET"}); err == nil {
		t.Fatal("accepted an untrusted TLS certificate")
	}
}

func TestSenderSupportsHTTPSWithTrustedCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com:8443" || r.URL.RequestURI() != "/secure?q=1" {
			t.Errorf("request authority/target = %q %q", r.Host, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "https://")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	sender := Sender{
		TrustedRoots: roots,
		Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}
	response, err := sender.Send(context.Background(), Request{URL: "https://example.com:8443/secure?q=1", Method: "GET"})
	if err != nil || response.Status != http.StatusNoContent {
		t.Fatalf("trusted HTTPS response=%#v err=%v", response, err)
	}
}

func TestSenderForwardsBinaryRequestAndReturnsOriginError(t *testing.T) {
	payload := []byte{0, 1, 255}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.RawQuery != "q=a%2Fb" {
			t.Errorf("request target mismatch: %s %s", r.Method, r.URL.String())
		}
		got := make([]byte, len(payload))
		_, _ = r.Body.Read(got)
		if string(got) != string(payload) {
			t.Errorf("request body %v", got)
		}
		if got := r.Header.Values("X-Test"); len(got) != 2 || got[0] != "first" || got[1] != "second" {
			t.Errorf("repeated header %q", got)
		}
		w.Header().Add("X-Result", "one")
		w.Header().Add("X-Result", "two")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	sender := Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	response, err := sender.Send(context.Background(), Request{URL: "http://example.com:80/test?q=a%2Fb", Method: "PATCH", Headers: map[string][]string{"X-Test": {"first", "second"}}, Body: &Body{Encoding: "base64", Data: base64.StdEncoding.EncodeToString(payload)}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != http.StatusTeapot || response.Body != base64.StdEncoding.EncodeToString(payload) || len(response.Headers["X-Result"]) != 2 {
		t.Fatalf("response mismatch: %#v", response)
	}
}
