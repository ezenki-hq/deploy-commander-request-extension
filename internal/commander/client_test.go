package commander

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestQueryUsesBasicAuthAndBoundBindings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/database/query" {
			t.Errorf("path = %s", r.URL.Path)
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "manager" || password != "secret" {
			t.Errorf("basic auth = %q %q %v", user, password, ok)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["query"] != "RETURN $value" {
			t.Errorf("query not preserved")
		}
		if body["bindings"].(map[string]any)["value"] != "untrusted" {
			t.Errorf("binding missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"status":"OK","result":1}]}`))
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, Username: "manager", Password: "secret", HTTP: server.Client()}
	if _, err := client.Query(context.Background(), "RETURN $value", map[string]any{"value": "untrusted"}); err != nil {
		t.Fatal(err)
	}
}

func TestQueryDoesNotExposeServerDiagnostic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "secret query and credential leaked", 500) }))
	defer server.Close()
	_, err := (Client{BaseURL: server.URL, HTTP: server.Client()}).Query(context.Background(), "secret", nil)
	if err == nil || err.Error() == "secret query and credential leaked" {
		t.Fatalf("diagnostic not sanitized: %v", err)
	}
}

func TestQueryRejectsStatementError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"status":"ERR","result":"private database detail"}]}`))
	}))
	defer server.Close()
	_, err := (Client{BaseURL: server.URL, HTTP: server.Client()}).Query(context.Background(), "RETURN 1", nil)
	if err == nil || err.Error() == "private database detail" {
		t.Fatalf("statement error was not sanitized: %v", err)
	}
}

func TestInspectTokenUsesNativeUncredentialedEndpointAndReturnsClaims(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/inspect" || r.Method != http.MethodPost {
			t.Errorf("request=%s %s", r.Method, r.URL.Path)
		}
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("token inspection unexpectedly used manager Basic credentials")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["token"] != "browser-token" {
			t.Errorf("inspection body=%v err=%v", body, err)
		}
		_, _ = w.Write([]byte(`{"manager_id":"sender","subject":"human-user","role":"admin"}`))
	}))
	defer server.Close()
	manager, subject, role, err := (Client{BaseURL: server.URL, HTTP: server.Client()}).InspectToken(context.Background(), "browser-token")
	if err != nil || manager != "sender" || subject != "human-user" || role != "admin" {
		t.Fatalf("claims=(%q,%q,%q) err=%v", manager, subject, role, err)
	}
}

func TestInspectTokenDoesNotForwardBearerThroughRedirect(t *testing.T) {
	var targetCalled atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetCalled.Store(true)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"manager_id":"sender","subject":"human","role":"admin"}`))
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, httptest.NewRequest(http.MethodPost, "/", nil), target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	if _, _, _, err := (Client{BaseURL: source.URL}).InspectToken(context.Background(), "sensitive-manager-token"); err == nil {
		t.Fatal("token inspection followed a redirect")
	}
	if targetCalled.Load() {
		t.Fatal("bearer token was forwarded to redirect target")
	}
}

func TestDatabaseQueryDoesNotFollowRedirect(t *testing.T) {
	var targetCalled atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetCalled.Store(true)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, httptest.NewRequest(http.MethodPost, "/", nil), target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	if _, err := (Client{BaseURL: source.URL, Username: "manager", Password: "sensitive-password"}).Query(context.Background(), "RETURN 1", nil); err == nil {
		t.Fatal("database query followed a redirect")
	}
	if targetCalled.Load() {
		t.Fatal("database credentials were forwarded to redirect target")
	}
}
