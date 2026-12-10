// Package turnstile verifies Cloudflare Turnstile tokens.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var (
	// ErrInvalid means Cloudflare answered and the token is not good for this request.
	ErrInvalid = errors.New("turnstile: token invalid")
	// ErrUnavailable means Cloudflare could not be reached or gave no usable answer.
	ErrUnavailable = errors.New("turnstile: verification unavailable")
)

type Verifier interface {
	Verify(ctx context.Context, token, action, remoteIP string) error
}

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

func (c *Client) Verify(ctx context.Context, token, action, remoteIP string) error {
	form := url.Values{
		"secret":   {c.secretKey},
		"response": {token},
		"remoteip": {remoteIP},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode >= http.StatusInternalServerError {
		return fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}

	var verifyResp siteverifyResponse
	if err := json.NewDecoder(res.Body).Decode(&verifyResp); err != nil {
		return fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}

	switch {
	case !verifyResp.Success:
		return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(verifyResp.ErrorCodes, ","))
	// Test keys answer with no action; they pass every token anyway.
	case verifyResp.Action != action && !verifyResp.Metadata.ResultWithTestingKey:
		return fmt.Errorf("%w: action %q, want %q", ErrInvalid, verifyResp.Action, action)
	case c.expectedHostname != "" && verifyResp.Hostname != c.expectedHostname:
		return fmt.Errorf("%w: hostname %q, want %q", ErrInvalid, verifyResp.Hostname, c.expectedHostname)
	}

	return nil
}
