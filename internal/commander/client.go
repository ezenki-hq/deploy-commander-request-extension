package commander

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	BaseURL, Username, Password string
	HTTP                        *http.Client
}
type QueryResult struct {
	Results []struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	} `json:"results"`
}

func (c Client) httpClient() *http.Client {
	client := http.Client{Timeout: 3 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

func (c Client) InspectToken(ctx context.Context, token string) (manager, subject, role string, err error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if !strings.HasSuffix(base, "/api/v1") {
		base += "/api/v1"
	}
	body, _ := json.Marshal(map[string]string{"token": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/auth/inspect", bytes.NewReader(body))
	if err != nil {
		return "", "", "", fmt.Errorf("create Commander token inspection request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("Commander token inspection unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("Commander token inspection rejected token")
	}
	var result struct {
		ManagerID string `json:"manager_id"`
		Subject   string `json:"subject"`
		Role      string `json:"role"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", "", "", fmt.Errorf("invalid Commander token response")
	}
	return result.ManagerID, result.Subject, result.Role, nil
}

func (c Client) Query(ctx context.Context, query string, bindings map[string]any) (QueryResult, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if !strings.HasSuffix(base, "/api/v1") {
		base += "/api/v1"
	}
	body, err := json.Marshal(map[string]any{"query": query, "bindings": bindings})
	if err != nil {
		return QueryResult{}, fmt.Errorf("encode Commander query")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/database/query", bytes.NewReader(body))
	if err != nil {
		return QueryResult{}, fmt.Errorf("create Commander request")
	}
	req.SetBasicAuth(c.Username, c.Password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return QueryResult{}, fmt.Errorf("Commander database unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return QueryResult{}, fmt.Errorf("Commander database returned status %d", resp.StatusCode)
	}
	var result QueryResult
	if err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&result); err != nil {
		return QueryResult{}, fmt.Errorf("invalid Commander database response")
	}
	for _, statement := range result.Results {
		if statement.Status != "OK" {
			return QueryResult{}, fmt.Errorf("Commander database query failed")
		}
	}
	return result, nil
}
