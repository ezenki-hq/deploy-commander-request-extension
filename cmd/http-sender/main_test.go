package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/commander"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/outbound"
)

func TestManagerRootRedirectsToEmbeddedManagementInterface(t *testing.T) {
	handler := newHandler("sender", "key", commander.Client{}, domains.Store{}, outbound.Sender{})
	root := httptest.NewRecorder()
	handler.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusTemporaryRedirect || root.Header().Get("Location") != "/manager.html" {
		t.Fatalf("root redirect status=%d location=%q", root.Code, root.Header().Get("Location"))
	}
	manager := httptest.NewRecorder()
	handler.ServeHTTP(manager, httptest.NewRequest(http.MethodGet, "/manager.html", nil))
	if manager.Code != http.StatusOK || !strings.Contains(manager.Body.String(), "./assets/manager-") {
		t.Fatalf("embedded manager status=%d body=%q", manager.Code, manager.Body.String())
	}
}

func TestHealthEndpointIsReady(t *testing.T) {
	handler := newHandler("sender", "key", commander.Client{}, domains.Store{}, outbound.Sender{})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusNoContent {
		t.Fatalf("health status=%d", response.Code)
	}
}
