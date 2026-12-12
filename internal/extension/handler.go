package extension

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/ezenki-hq/deploy-commander-request-extension/internal/domains"
	"github.com/ezenki-hq/deploy-commander-request-extension/internal/outbound"
)

type Registry interface {
	Register(context.Context, string, string) (domains.Registration, error)
	ListForManager(context.Context, string, int, int) ([]domains.Registration, error)
	Remove(context.Context, string, string) error
	IsApproved(context.Context, string, string) (bool, error)
	ClaimRequest(context.Context, string, time.Time) error
}

type Handler struct {
	ManagerID, SigningKey string
	Domains               Registry
	Sender                outbound.Sender
	Now                   func() time.Time
}

// Commander base64-encodes this response body into its own response envelope.
// Keep the signed extension JSON below 700 KiB so that outer encoding and
// envelope metadata remain under Commander's 1 MiB response ceiling.
const maxExtensionResponseBody = 700 << 10

type operation struct {
	Operation string           `json:"operation"`
	Domain    string           `json:"domain"`
	Limit     int              `json:"limit"`
	Offset    int              `json:"offset"`
	Request   outbound.Request `json:"request"`
}
type envelopeInput struct {
	ExtensionManagerID string          `json:"extension_manager_id"`
	CallingManagerID   string          `json:"calling_manager_id"`
	Metadata           json.RawMessage `json:"metadata"`
	RequestID          string          `json:"request_id"`
	IssuedAt           time.Time       `json:"issued_at"`
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "extension request exceeds 1 MiB")
		return
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	e, err := VerifyRequest(r, raw, h.SigningKey, h.ManagerID, now)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "extension authentication failed")
		return
	}
	if e.CallingManagerID == h.ManagerID {
		writeError(w, http.StatusForbidden, "forbidden", "sender cannot call its own extension")
		return
	}
	if err = h.Domains.ClaimRequest(r.Context(), e.RequestID, e.IssuedAt.Add(61*time.Second)); err != nil {
		if errors.Is(err, domains.ErrReplay) {
			writeError(w, http.StatusConflict, "replayed_request", "request was already processed")
		} else {
			writeError(w, http.StatusServiceUnavailable, "replay_store_unavailable", "extension replay protection unavailable")
		}
		return
	}
	var op operation
	if err = json.Unmarshal(e.Metadata, &op); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_operation", "invalid extension operation")
		return
	}
	var result any
	switch op.Operation {
	case "registerDomain":
		result, err = h.Domains.Register(r.Context(), e.CallingManagerID, op.Domain)
	case "listDomains":
		result, err = h.Domains.ListForManager(r.Context(), e.CallingManagerID, op.Limit, op.Offset)
	case "removeDomain":
		err = h.Domains.Remove(r.Context(), e.CallingManagerID, op.Domain)
		result = map[string]bool{"removed": err == nil}
	case "sendRequest":
		parsed, parseErr := url.Parse(op.Request.URL)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "invalid_destination", "invalid destination URL")
			return
		}
		approved, checkErr := h.Domains.IsApproved(r.Context(), e.CallingManagerID, parsed.Hostname())
		if checkErr != nil {
			if errors.Is(checkErr, domains.ErrInvalidHostname) {
				writeError(w, http.StatusBadRequest, "invalid_destination", "invalid destination hostname")
			} else {
				writeError(w, http.StatusServiceUnavailable, "approval_unavailable", "domain approval service unavailable")
			}
			return
		}
		if !approved {
			writeError(w, http.StatusForbidden, "domain_not_approved", "request domain is not approved")
			return
		}
		result, err = h.Sender.Send(r.Context(), op.Request)
		if err != nil {
			var failure outbound.Failure
			if errors.As(err, &failure) {
				switch failure.Kind {
				case outbound.FailureInvalid:
					writeError(w, http.StatusBadRequest, "invalid_request", failure.Error())
				case outbound.FailureResponse:
					writeError(w, http.StatusBadGateway, "response_too_large", failure.Error())
				default:
					writeError(w, http.StatusBadGateway, "network_error", failure.Error())
				}
			} else {
				writeError(w, http.StatusBadGateway, "network_error", "HTTP request failed")
			}
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "unknown_operation", "unknown extension operation")
		return
	}
	if err != nil {
		if errors.Is(err, domains.ErrInvalidHostname) {
			writeError(w, http.StatusBadRequest, "invalid_domain", "invalid domain hostname")
		} else {
			writeError(w, http.StatusServiceUnavailable, "operation_unavailable", "domain service unavailable")
		}
		return
	}
	response, marshalErr := json.Marshal(map[string]any{"ok": true, "result": result})
	if marshalErr != nil {
		writeError(w, http.StatusInternalServerError, "response_encoding_failed", "could not encode extension response")
		return
	}
	if len(response)+1 > maxExtensionResponseBody {
		writeError(w, http.StatusRequestEntityTooLarge, "response_too_large", "extension response exceeds the transport-safe limit")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = bytes.NewBuffer(response).WriteTo(w)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": map[string]string{"code": code, "message": message}})
}
