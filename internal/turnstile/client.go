// Package turnstile verifies Cloudflare Turnstile tokens.
package turnstile

import (
	"context"
	"encoding/json"
	"fmt"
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

// tokenErrorCodes are the siteverify error codes caused by the token itself.
// Any other code (bad secret, bad request, internal-error) is our setup or
// Cloudflare failing, not the user.
var tokenErrorCodes = map[string]bool{
	"missing-input-response": true,
	"invalid-input-response": true,
	"timeout-or-duplicate":   true,
}

// Verify reports whether the token is good for this action. false with a nil
// error means the token was rejected; an error means no trustworthy answer
// (Cloudflare unreachable or failing, or a bad secret).
func (c *Client) Verify(ctx context.Context, token, action, remoteIP string) (valid bool, err error) {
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

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return false, fmt.Errorf("turnstile: unexpected status %d", res.StatusCode)
	}

	var verifyResp siteverifyResponse
	if err := json.NewDecoder(res.Body).Decode(&verifyResp); err != nil {
		return false, fmt.Errorf("turnstile: decode response: %w", err)
	}

	if !verifyResp.Success {
		for _, code := range verifyResp.ErrorCodes {
			if !tokenErrorCodes[code] {
				return false, fmt.Errorf("turnstile: error codes %s", strings.Join(verifyResp.ErrorCodes, ","))
			}
		}
		return false, nil
	}

	// Test keys answer with no action; they pass every token anyway.
	if verifyResp.Action != action && !verifyResp.Metadata.ResultWithTestingKey {
		return false, nil
	}
	if c.expectedHostname != "" && verifyResp.Hostname != c.expectedHostname {
		return false, nil
	}

	return true, nil
}
