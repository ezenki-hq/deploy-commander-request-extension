package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
)

type fakeInspector struct {
	identity Identity
	err      error
}

func (f fakeInspector) Inspect(context.Context, string) (Identity, error) { return f.identity, f.err }

type fakeRegistry struct{ transitions int }

func (*fakeRegistry) ListForAdmin(context.Context, string, string, domains.Status, int, int) ([]domains.Registration, error) {
	return []domains.Registration{}, nil
}
func (f *fakeRegistry) Transition(context.Context, string, string, domains.Status, domains.Status) error {
	f.transitions++
	return nil
}

func TestHandlerRequiresHumanAdminOfThisManager(t *testing.T) {
	for _, identity := range []Identity{{ManagerID: "sender", Role: "admin"}, {ManagerID: "sender", UserID: "human", Role: "owner"}, {ManagerID: "other", UserID: "human", Role: "admin"}, {ManagerID: "sender", UserID: "human", Role: "member"}, {ManagerID: "sender", UserID: "human", Role: "ADMIN"}} {
		h := Handler{ManagerID: "sender", Inspector: fakeInspector{identity: identity}, Domains: &fakeRegistry{}}
		r := httptest.NewRequest(http.MethodGet, "/admin/domains", nil)
		r.Header.Set("Authorization", "Bearer token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("identity %#v returned %d", identity, w.Code)
		}
	}
}

func TestHandlerRejectsMissingOrUnverifiableBearer(t *testing.T) {
	for _, authorization := range []string{"", "Bearer ", "Bearer invalid"} {
		h := Handler{ManagerID: "sender", Inspector: fakeInspector{identity: Identity{ManagerID: "sender", UserID: "human", Role: "admin"}, err: errors.New("invalid token")}, Domains: &fakeRegistry{}}
		r := httptest.NewRequest(http.MethodGet, "/admin/domains", nil)
		r.Header.Set("Authorization", authorization)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
			t.Errorf("authorization %q status=%d", authorization, w.Code)
		}
	}
}

func TestHandlerRejectsManagerIdentityInApprovalPayload(t *testing.T) {
	registry := &fakeRegistry{}
	h := Handler{ManagerID: "sender", Inspector: fakeInspector{identity: Identity{ManagerID: "sender", UserID: "human", Role: "admin"}}, Domains: registry}
	r := httptest.NewRequest(http.MethodPost, "/admin/domains", strings.NewReader(`{"manager_id":"one","domain":"example.com","from":"pending","to":"approved","calling_manager_id":"two"}`))
	r.Header.Set("Authorization", "Bearer token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || registry.transitions != 0 {
		t.Fatalf("untrusted identity payload status=%d transitions=%d", w.Code, registry.transitions)
	}
}

func TestHandlerAcceptsScopedAdminTransition(t *testing.T) {
	registry := &fakeRegistry{}
	h := Handler{ManagerID: "sender", Inspector: fakeInspector{identity: Identity{ManagerID: "sender", UserID: "human", Role: "admin"}}, Domains: registry}
	r := httptest.NewRequest(http.MethodPost, "/admin/domains", strings.NewReader(`{"manager_id":"caller","domain":"example.com","from":"pending","to":"approved"}`))
	r.Header.Set("Authorization", "Bearer token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || registry.transitions != 1 {
		t.Fatalf("status=%d transitions=%d", w.Code, registry.transitions)
	}
}

func TestSenderOperatorCannotApproveItsOwnRegistration(t *testing.T) {
	registry := &fakeRegistry{}
	h := Handler{ManagerID: "sender", Inspector: fakeInspector{identity: Identity{ManagerID: "sender", UserID: "human", Role: "admin"}}, Domains: registry}
	r := httptest.NewRequest(http.MethodPost, "/admin/domains", strings.NewReader(`{"manager_id":"sender","domain":"example.com","from":"pending","to":"approved"}`))
	r.Header.Set("Authorization", "Bearer token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || registry.transitions != 0 {
		t.Fatalf("status=%d transitions=%d", w.Code, registry.transitions)
	}
}
