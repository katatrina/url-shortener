// Package turnstile verifies Cloudflare Turnstile tokens.
package turnstile

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

type Client struct {
	secretKey        string
	expectedHostname string
	endpoint         string
	httpClient       *http.Client
}

// NewClient returns a client; an empty expectedHostname skips the hostname check.
func NewClient(secretKey, expectedHostname string) *Client {
	return &Client{
		secretKey:        secretKey,
		expectedHostname: expectedHostname,
		endpoint:         defaultEndpoint,
		httpClient:       &http.Client{Timeout: 3 * time.Second},
	}
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	Action     string   `json:"action"`
	Hostname   string   `json:"hostname"`
	ErrorCodes []string `json:"error-codes"`
	Metadata   struct {
		ResultWithTestingKey bool `json:"result_with_testing_key"`
	} `json:"metadata"`
}

// Verify reports whether the token is good for this action. An error just means
// Cloudflare could not be reached or gave no usable answer.
func (c *Client) Verify(ctx context.Context, token, action, remoteIP string) (bool, error) {
	form := url.Values{
		"secret":   {c.secretKey},
		"response": {token},
		"remoteip": {remoteIP},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode >= 500 {
		return false, fmt.Errorf("turnstile: unexpected status %d", res.StatusCode)
	}

	var verifyResp siteverifyResponse
	if err := json.NewDecoder(res.Body).Decode(&verifyResp); err != nil {
		return false, fmt.Errorf("turnstile: decode response: %w", err)
	}

	var reason string
	switch {
	case !verifyResp.Success:
		reason = "error codes " + strings.Join(verifyResp.ErrorCodes, ",")
	case verifyResp.Action != action && !verifyResp.Metadata.ResultWithTestingKey: // Test keys answer with no action; they pass every token anyway.
		reason = fmt.Sprintf("action %q, want %q", verifyResp.Action, action)
	case c.expectedHostname != "" && verifyResp.Hostname != c.expectedHostname:
		reason = fmt.Sprintf("hostname %q, want %q", verifyResp.Hostname, c.expectedHostname)
	default:
		return true, nil
	}

	slog.DebugContext(ctx, "turnstile token rejected", slog.String("reason", reason))
	return false, nil
}
