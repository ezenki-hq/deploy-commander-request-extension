package extension

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Envelope struct {
	ExtensionManagerID string `json:"extension_manager_id"`
	CallingManagerID   string `json:"calling_manager_id"`
	User               *struct {
		ID string `json:"id"`
	} `json:"user"`
	Metadata  json.RawMessage `json:"metadata"`
	RequestID string          `json:"request_id"`
	IssuedAt  time.Time       `json:"issued_at"`
}

func Verify(raw []byte, signature, key, expectedManager string, now time.Time) (Envelope, error) {
	var e Envelope
	parts := strings.SplitN(signature, "=", 2)
	if len(parts) != 2 || parts[0] != "sha256" {
		return e, fmt.Errorf("invalid signature")
	}
	want, err := hex.DecodeString(parts[1])
	if err != nil {
		return e, fmt.Errorf("invalid signature")
	}
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(raw)
	if !hmac.Equal(want, mac.Sum(nil)) {
		return e, fmt.Errorf("invalid signature")
	}
	if err = json.Unmarshal(raw, &e); err != nil {
		return e, fmt.Errorf("invalid envelope")
	}
	if e.ExtensionManagerID != expectedManager || e.CallingManagerID == "" || e.RequestID == "" {
		return e, fmt.Errorf("invalid envelope identity")
	}
	if delta := now.Sub(e.IssuedAt); delta > 60*time.Second || delta < -60*time.Second {
		return e, fmt.Errorf("expired envelope")
	}
	return e, nil
}

func VerifyRequest(r *http.Request, raw []byte, key, expectedManager string, now time.Time) (Envelope, error) {
	return Verify(raw, r.Header.Get("X-Commander-Extension-Signature"), key, expectedManager, now)
}
