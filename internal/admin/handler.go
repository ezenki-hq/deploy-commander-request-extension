package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
)

type Identity struct {
	ManagerID string `json:"manager_id"`
	UserID    string `json:"subject"`
	Role      string `json:"role"`
}
type Inspector interface {
	Inspect(context.Context, string) (Identity, error)
}
type Registry interface {
	ListForAdmin(context.Context, string, string, domains.Status, int, int) ([]domains.Registration, error)
	Transition(context.Context, string, string, domains.Status, domains.Status) error
}
type Handler struct {
	ManagerID string
	Inspector Inspector
	Domains   Registry
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" || token == r.Header.Get("Authorization") {
		writeAdminError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	identity, err := h.Inspector.Inspect(r.Context(), token)
	if err != nil || identity.ManagerID != h.ManagerID || identity.UserID == "" || !isAdministrator(identity.Role) {
		writeAdminError(w, http.StatusForbidden, "administrator access required")
		return
	}
	if r.Method == http.MethodGet {
		h.list(w, r)
		return
	}
	h.transition(w, r)
}

func isAdministrator(role string) bool {
	return role == "admin"
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	offset := 0
	if value := q.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			writeAdminError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}
	if value := q.Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed > 1_000_000 {
			writeAdminError(w, http.StatusBadRequest, "invalid offset")
			return
		}
		offset = parsed
	}
	if len(q.Get("manager")) > 128 || len(q.Get("domain")) > 253 {
		writeAdminError(w, http.StatusBadRequest, "invalid filter")
		return
	}
	status := domains.Status(q.Get("status"))
	if status != "" && status != domains.Pending && status != domains.Approved && status != domains.Denied {
		writeAdminError(w, http.StatusBadRequest, "invalid status")
		return
	}
	rows, err := h.Domains.ListForAdmin(r.Context(), q.Get("manager"), q.Get("domain"), status, limit, offset)
	if err != nil {
		if errors.Is(err, domains.ErrInvalidFilter) {
			writeAdminError(w, http.StatusBadRequest, "invalid filter")
		} else {
			writeAdminError(w, http.StatusServiceUnavailable, "domain registry unavailable")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows, "limit": limit, "offset": offset})
}

type transitionInput struct {
	ManagerID string         `json:"manager_id"`
	Domain    string         `json:"domain"`
	From      domains.Status `json:"from"`
	To        domains.Status `json:"to"`
}

func (h Handler) transition(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeAdminError(w, http.StatusBadRequest, "invalid request")
		return
	}
	var input transitionInput
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&input); err != nil || input.ManagerID == "" || input.Domain == "" {
		writeAdminError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if input.From != domains.Pending && input.From != domains.Approved && input.From != domains.Denied || input.To != domains.Pending && input.To != domains.Approved && input.To != domains.Denied {
		writeAdminError(w, http.StatusBadRequest, "invalid status transition")
		return
	}
	if input.ManagerID == h.ManagerID {
		writeAdminError(w, http.StatusForbidden, "sender cannot approve its own registrations")
		return
	}
	if err = h.Domains.Transition(r.Context(), input.ManagerID, input.Domain, input.From, input.To); err != nil {
		switch {
		case errors.Is(err, domains.ErrInvalidHostname), errors.Is(err, domains.ErrInvalidStatus):
			writeAdminError(w, http.StatusBadRequest, "invalid registration transition")
		case errors.Is(err, domains.ErrConflict):
			writeAdminError(w, http.StatusConflict, "registration changed or was removed")
		default:
			writeAdminError(w, http.StatusServiceUnavailable, "domain registry unavailable")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated_at": time.Now().UTC()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeAdminError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
