package extension

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/outbound"
)

type registryFake struct {
	mu            sync.Mutex
	caller        string
	registrations []domains.Registration
	approved      bool
	approvalErr   error
	claimed       int
	claimErr      error
	listResult    []domains.Registration
}

func (f *registryFake) Register(_ context.Context, manager, domain string) (domains.Registration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caller = manager
	r := domains.Registration{ManagerID: manager, Domain: domain, Status: domains.Pending}
	f.registrations = append(f.registrations, r)
	return r, nil
}
func (f *registryFake) ListForManager(_ context.Context, manager string, _, _ int) ([]domains.Registration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caller = manager
	if f.listResult != nil {
		return f.listResult, nil
	}
	return f.registrations, nil
}
func (f *registryFake) Remove(_ context.Context, manager, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caller = manager
	return nil
}
func (f *registryFake) IsApproved(_ context.Context, manager, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caller = manager
	return f.approved, f.approvalErr
}
func (f *registryFake) ClaimRequest(context.Context, string, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claimed++
	return f.claimErr
}

func TestHandlerProcessesMoreThanTenConcurrentCallsFromOneManager(t *testing.T) {
	store := &registryFake{}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	const requests = 16
	var workers sync.WaitGroup
	statuses := make(chan int, requests)
	for i := 0; i < requests; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			raw, sig := signedEnvelope(t, "sender", "caller-a", fmt.Sprintf("r-%d", i), map[string]any{"operation": "registerDomain", "domain": fmt.Sprintf("d%d.example.com", i)})
			r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
			r.Header.Set("X-Commander-Extension-Signature", sig)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			statuses <- w.Code
		}(i)
	}
	workers.Wait()
	close(statuses)
	for status := range statuses {
		if status != http.StatusOK {
			t.Errorf("concurrent request returned %d", status)
		}
	}
	if len(store.registrations) != requests {
		t.Fatalf("processed %d of %d requests", len(store.registrations), requests)
	}
}

func signedEnvelope(t *testing.T, manager, caller, request string, metadata any) ([]byte, string) {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"extension_manager_id": manager, "calling_manager_id": caller, "request_id": request, "issued_at": time.Now().UTC(), "metadata": metadata})
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("key"))
	_, _ = mac.Write(encoded)
	return encoded, "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestHandlerScopesRegistrationToSignedCaller(t *testing.T) {
	store := &registryFake{}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	raw, sig := signedEnvelope(t, "sender", "caller-a", "r1", map[string]any{"operation": "registerDomain", "domain": "example.com", "manager_id": "caller-b"})
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", sig)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || store.caller != "caller-a" || store.claimed != 1 {
		t.Fatalf("status=%d caller=%s claims=%d", w.Code, store.caller, store.claimed)
	}
}

func TestHandlerChecksApprovalBeforeSend(t *testing.T) {
	store := &registryFake{}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	raw, sig := signedEnvelope(t, "sender", "caller-a", "r2", map[string]any{"operation": "sendRequest", "request": map[string]any{"url": "http://example.com:8080/path", "method": "GET"}})
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", sig)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || store.caller != "caller-a" {
		t.Fatalf("status=%d checked caller=%s", w.Code, store.caller)
	}
}

func TestHandlerFailsClosedWhenApprovalStoreIsUnavailable(t *testing.T) {
	store := &registryFake{approved: true, approvalErr: context.DeadlineExceeded}
	dialed := false
	h := Handler{
		ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now,
		Sender: outbound.Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
			dialed = true
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		}},
	}
	raw, signature := signedEnvelope(t, "sender", "caller-a", "approval-store-error", map[string]any{"operation": "sendRequest", "request": map[string]any{"url": "https://api.example.com/", "method": "GET"}})
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", signature)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || dialed {
		t.Fatalf("approval store failure status=%d dialed=%v", w.Code, dialed)
	}
}

func TestHandlerForwardsApprovedRequestAndAppliesRevocationImmediately(t *testing.T) {
	var originCalls int
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originCalls++
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.URL.RequestURI() != "/items?q=a%2Fb" || r.Header.Get("X-Caller") != "manager-a" || string(body) != "payload" {
			t.Errorf("origin request method=%q uri=%q header=%q body=%q err=%v", r.Method, r.URL.RequestURI(), r.Header.Get("X-Caller"), body, err)
		}
		w.Header().Add("X-Origin", "one")
		w.Header().Add("X-Origin", "two")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte{0, 1, 255})
	}))
	defer origin.Close()
	address := strings.TrimPrefix(origin.URL, "http://")
	store := &registryFake{approved: true}
	h := Handler{
		ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now,
		Sender: outbound.Sender{
			Resolve: func(context.Context, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
			},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, address)
			},
		},
	}
	call := func(requestID string) *httptest.ResponseRecorder {
		t.Helper()
		raw, signature := signedEnvelope(t, "sender", "caller-a", requestID, map[string]any{"operation": "sendRequest", "request": map[string]any{
			"url": "http://api.example.com:8088/items?q=a%2Fb", "method": "POST",
			"headers": map[string][]string{"X-Caller": {"manager-a"}},
			"body":    map[string]string{"encoding": "text", "data": "payload"},
		}})
		r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
		r.Header.Set("X-Commander-Extension-Signature", signature)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	first := call("approved-call")
	if first.Code != http.StatusOK {
		t.Fatalf("approved request returned status %d: %s", first.Code, first.Body.String())
	}
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Status   int                 `json:"status"`
			Headers  map[string][]string `json:"headers"`
			Body     string              `json:"body"`
			Encoding string              `json:"encoding"`
		} `json:"result"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	decodedBody, err := base64.StdEncoding.DecodeString(response.Result.Body)
	if err != nil || !response.OK || response.Result.Status != http.StatusTeapot || string(decodedBody) != string([]byte{0, 1, 255}) || response.Result.Encoding != "base64" || len(response.Result.Headers["X-Origin"]) != 2 {
		t.Fatalf("origin response was not preserved: %#v decoded=%v err=%v", response, decodedBody, err)
	}

	store.approved = false
	second := call("revoked-call")
	if second.Code != http.StatusForbidden || originCalls != 1 {
		t.Fatalf("revoked request status=%d origin calls=%d", second.Code, originCalls)
	}
}

func TestHandlerRejectsReplayAndSelfCall(t *testing.T) {
	store := &registryFake{claimErr: domains.ErrReplay}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	for _, caller := range []string{"another-manager", "sender"} {
		raw, sig := signedEnvelope(t, "sender", caller, "r3", map[string]any{"operation": "listDomains"})
		r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
		r.Header.Set("X-Commander-Extension-Signature", sig)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		expected := http.StatusConflict
		if caller == "sender" {
			expected = http.StatusForbidden
		}
		if w.Code != expected {
			t.Errorf("caller %s status %d", caller, w.Code)
		}
	}
}

func TestHandlerReportsReplayStoreAvailabilitySeparately(t *testing.T) {
	store := &registryFake{claimErr: context.DeadlineExceeded}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	raw, sig := signedEnvelope(t, "sender", "caller-a", "store-unavailable", map[string]any{"operation": "listDomains"})
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", sig)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("store outage returned %d", w.Code)
	}
}

func TestHandlerRejectsMissingBadAndWrongTargetSignatures(t *testing.T) {
	store := &registryFake{}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	raw, goodSignature := signedEnvelope(t, "sender", "caller-a", "auth-test", map[string]any{"operation": "listDomains"})
	for _, signature := range []string{"", "sha256=00", goodSignature} {
		body := raw
		if signature == goodSignature {
			body, signature = signedEnvelope(t, "other-extension", "caller-a", "wrong-target", map[string]any{"operation": "listDomains"})
		}
		r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(body))
		if signature != goodSignature {
			r.Header.Set("X-Commander-Extension-Signature", signature)
		} else {
			r.Header.Set("X-Commander-Extension-Signature", goodSignature)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("signature %q returned %d", signature, w.Code)
		}
	}
}

func TestHandlerRejectsMalformedAndStaleEnvelopes(t *testing.T) {
	store := &registryFake{}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	for _, issued := range []time.Time{time.Now().Add(-time.Minute - time.Second), time.Now().Add(time.Minute + time.Second)} {
		raw, signature := signedEnvelope(t, "sender", "caller-a", issued.Format(time.RFC3339Nano), map[string]any{"operation": "listDomains"})
		// Re-sign a valid envelope carrying an out-of-window timestamp.
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		body["issued_at"] = issued
		raw, _ = json.Marshal(body)
		mac := hmac.New(sha256.New, []byte("key"))
		_, _ = mac.Write(raw)
		signature = "sha256=" + hex.EncodeToString(mac.Sum(nil))
		r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
		r.Header.Set("X-Commander-Extension-Signature", signature)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("timestamp %s returned %d", issued, w.Code)
		}
	}
	malformed := []byte("{")
	mac := hmac.New(sha256.New, []byte("key"))
	_, _ = mac.Write(malformed)
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(malformed))
	r.Header.Set("X-Commander-Extension-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("malformed signed envelope returned %d", w.Code)
	}
}

func TestHandlerRejectsOversizedSerializedResponse(t *testing.T) {
	store := &registryFake{listResult: []domains.Registration{{ManagerID: "caller", Domain: strings.Repeat("x", 1<<20), Status: domains.Approved}}}
	h := Handler{ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now}
	raw, sig := signedEnvelope(t, "sender", "caller", "large-response", map[string]any{"operation": "listDomains"})
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", sig)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestHandlerDoesNotEchoSensitiveRequestOrResolverDetails(t *testing.T) {
	store := &registryFake{approved: true}
	h := Handler{
		ManagerID: "sender", SigningKey: "key", Domains: store, Now: time.Now,
		Sender: outbound.Sender{Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return nil, fmt.Errorf("private resolver detail")
		}},
	}
	requestSecret := "request-credential-value"
	responseSecret := "response-body-value"
	metadata := map[string]any{"operation": "sendRequest", "request": map[string]any{
		"url": "https://api.example.com/", "method": "POST",
		"headers": map[string][]string{"Authorization": {requestSecret}},
		"body":    map[string]string{"encoding": "text", "data": responseSecret},
	}}
	raw, signature := signedEnvelope(t, "sender", "caller-a", "sensitive-request", metadata)
	r := httptest.NewRequest(http.MethodPost, "/commander/extensions/sender", bytes.NewReader(raw))
	r.Header.Set("X-Commander-Extension-Signature", signature)
	previousOutput := log.Writer()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previousOutput) })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	for _, secret := range []string{requestSecret, responseSecret, "private resolver detail"} {
		if strings.Contains(w.Body.String(), secret) || strings.Contains(logs.String(), secret) {
			t.Fatalf("sensitive value appeared in response or logs: %q", secret)
		}
	}
	if w.Code != http.StatusBadGateway {
		t.Fatalf("resolver failure returned status %d", w.Code)
	}
}
