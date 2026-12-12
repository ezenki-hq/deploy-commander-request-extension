package outbound

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

func FromEnvironment() (Sender, error) {
	sender := Sender{Timeout: DefaultTimeout, MaxRequestBody: DefaultRequestBodyLimit, MaxResponseBody: DefaultResponseBodyLimit}
	if raw := os.Getenv("HTTP_SENDER_TIMEOUT_SECONDS"); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds < 1 || time.Duration(seconds)*time.Second > DefaultTimeout {
			return Sender{}, fmt.Errorf("HTTP_SENDER_TIMEOUT_SECONDS must be between 1 and 9")
		}
		sender.Timeout = time.Duration(seconds) * time.Second
	}
	if raw := os.Getenv("HTTP_SENDER_MAX_REQUEST_BODY"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || limit < 1 || limit > DefaultRequestBodyLimit {
			return Sender{}, fmt.Errorf("HTTP_SENDER_MAX_REQUEST_BODY exceeds the transport-safe range")
		}
		sender.MaxRequestBody = limit
	}
	if raw := os.Getenv("HTTP_SENDER_MAX_RESPONSE_BODY"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || limit < 1 || limit > DefaultResponseBodyLimit {
			return Sender{}, fmt.Errorf("HTTP_SENDER_MAX_RESPONSE_BODY exceeds the transport-safe range")
		}
		sender.MaxResponseBody = limit
	}
	return sender, nil
}
