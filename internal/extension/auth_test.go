package extension

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestVerifyUsesSignedCallingIdentity(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	raw := []byte(`{"extension_manager_id":"sender","calling_manager_id":"caller-a","request_id":"request-1","issued_at":"2026-12-12T00:00:00Z","metadata":{"operation":"listDomains","manager_id":"caller-b"}}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(raw)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	envelope, err := Verify(raw, signature, "secret", "sender", now)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.CallingManagerID != "caller-a" {
		t.Fatalf("caller identity = %q", envelope.CallingManagerID)
	}
	if _, err = Verify(raw, signature, "secret", "other-sender", now); err == nil {
		t.Fatal("accepted wrong extension manager")
	}
}

func TestVerifyRejectsModifiedExpiredAndBadSignature(t *testing.T) {
	now := time.Now().UTC()
	raw := []byte(`{"extension_manager_id":"sender","calling_manager_id":"caller","request_id":"r","issued_at":"` + now.Format(time.RFC3339Nano) + `"}`)
	mac := hmac.New(sha256.New, []byte("key"))
	_, _ = mac.Write(raw)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if _, err := Verify(append(raw, ' '), sig, "key", "sender", now); err == nil {
		t.Fatal("accepted modified bytes")
	}
	if _, err := Verify(raw, "sha256=00", "key", "sender", now); err == nil {
		t.Fatal("accepted invalid signature")
	}
	if _, err := Verify(raw, sig, "key", "sender", now.Add(61*time.Second)); err == nil {
		t.Fatal("accepted stale request")
	}
}
