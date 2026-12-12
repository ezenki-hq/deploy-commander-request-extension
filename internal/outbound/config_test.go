package outbound

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFromEnvironmentUsesTransportSafeDefaults(t *testing.T) {
	t.Setenv("HTTP_SENDER_TIMEOUT_SECONDS", "")
	t.Setenv("HTTP_SENDER_MAX_REQUEST_BODY", "")
	t.Setenv("HTTP_SENDER_MAX_RESPONSE_BODY", "")
	sender, err := FromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if sender.Timeout != 9*time.Second || sender.MaxRequestBody != DefaultRequestBodyLimit || sender.MaxResponseBody != DefaultResponseBodyLimit {
		t.Fatalf("unexpected defaults: %#v", sender)
	}
}

func TestFromEnvironmentValidatesLowerLimitsAndRejectsOversize(t *testing.T) {
	t.Setenv("HTTP_SENDER_TIMEOUT_SECONDS", "4")
	t.Setenv("HTTP_SENDER_MAX_REQUEST_BODY", "1024")
	t.Setenv("HTTP_SENDER_MAX_RESPONSE_BODY", "2048")
	sender, err := FromEnvironment()
	if err != nil || sender.Timeout != 4*time.Second || sender.MaxRequestBody != 1024 || sender.MaxResponseBody != 2048 {
		t.Fatalf("config=%#v err=%v", sender, err)
	}
	t.Setenv("HTTP_SENDER_MAX_REQUEST_BODY", "999999999")
	if _, err = FromEnvironment(); err == nil {
		t.Fatal("accepted an unsafe request body limit")
	}
}

func TestSenderNeverAllowsConfiguredLimitAboveTransportCap(t *testing.T) {
	_, err := (Sender{MaxRequestBody: DefaultRequestBodyLimit + 1}).Send(context.Background(), Request{URL: "http://example.com", Method: "POST", Body: &Body{Encoding: "text", Data: strings.Repeat("x", int(DefaultRequestBodyLimit+1))}})
	if err == nil {
		t.Fatal("accepted body exceeding transport ceiling")
	}
}
