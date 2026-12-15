package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	resendEndpoint  = "https://api.resend.com/emails"
	resendUserAgent = "url-shortener/1.0" // Resend rejects requests without a User-Agent; set our own rather than rely on Go's default.
)

// ResendSender sends mails through the Resend HTTP API.
type ResendSender struct {
	apiKey     string
	from       string
	endpoint   string
	httpClient *http.Client
}

func NewResendSender(apiKey, from string) *ResendSender {
	return &ResendSender{
		apiKey:     apiKey,
		from:       from,
		endpoint:   resendEndpoint,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}

// resendErrorResponse is the JSON body Resend sends with a non-2xx status.
// Not a documented schema. Messages seen so far name things like the sender
// domain, never the recipient, but that isn't guaranteed.
type resendErrorResponse struct {
	StatusCode int    `json:"statusCode"`
	Name       string `json:"name"`
	Message    string `json:"message"`
}

func (s *ResendSender) Send(ctx context.Context, msg Message) error {
	body, err := json.Marshal(resendRequest{
		From:    s.from,
		To:      []string{msg.To},
		Subject: msg.Subject,
		Text:    msg.Text,
		HTML:    msg.HTML,
	})
	if err != nil {
		return fmt.Errorf("encode resend request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build resend request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", resendUserAgent)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call resend: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Any 2xx means sent; the docs don't promise a specific status.
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		return nil
	}

	var errResp resendErrorResponse
	_ = json.NewDecoder(resp.Body).Decode(&errResp)
	return fmt.Errorf("resend responded %d (name=%q message=%q)", resp.StatusCode, errResp.Name, errResp.Message)
}
