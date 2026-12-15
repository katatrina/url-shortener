// Package safebrowsing checks URLs against the Google Safe Browsing Lookup API (v4).
package safebrowsing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const defaultEndpoint = "https://safebrowsing.googleapis.com/v4/threatMatches:find"

type Client struct {
	apiKey     string
	endpoint   string
	httpClient *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{
		apiKey:     apiKey,
		endpoint:   defaultEndpoint,
		httpClient: &http.Client{Timeout: 3 * time.Second},
	}
}

type threatEntry struct {
	URL string `json:"url"`
}

type findRequest struct {
	Client struct {
		ClientID      string `json:"clientId"`
		ClientVersion string `json:"clientVersion"`
	} `json:"client"`
	ThreatInfo struct {
		ThreatTypes      []string      `json:"threatTypes"`
		PlatformTypes    []string      `json:"platformTypes"`
		ThreatEntryTypes []string      `json:"threatEntryTypes"`
		ThreatEntries    []threatEntry `json:"threatEntries"`
	} `json:"threatInfo"`
}

type findResponse struct {
	Matches []json.RawMessage `json:"matches"`
}

// errorResponse is the error body Google APIs send with a non-2xx status.
type errorResponse struct {
	Error struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

// IsUnsafe reports whether Safe Browsing lists the URL as malware, phishing or unwanted software.
func (c *Client) IsUnsafe(ctx context.Context, url string) (bool, error) {
	var body findRequest
	body.Client.ClientID = "url-shortener"
	body.Client.ClientVersion = "1.0"
	body.ThreatInfo.ThreatTypes = []string{"MALWARE", "SOCIAL_ENGINEERING", "UNWANTED_SOFTWARE", "POTENTIALLY_HARMFUL_APPLICATION"}
	body.ThreatInfo.PlatformTypes = []string{"ANY_PLATFORM"}
	body.ThreatInfo.ThreatEntryTypes = []string{"URL"}
	body.ThreatInfo.ThreatEntries = []threatEntry{{URL: url}}

	payload, err := json.Marshal(body)
	if err != nil {
		return false, fmt.Errorf("safe browsing: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return false, fmt.Errorf("safe browsing: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// In a header rather than the query string, so the key never ends up in logged URLs.
	req.Header.Set("X-Goog-Api-Key", c.apiKey)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("safe browsing: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < 200 || res.StatusCode > 299 {
		// The body says why (bad key, API not enabled, quota); read best effort.
		var errResp errorResponse
		_ = json.NewDecoder(res.Body).Decode(&errResp)
		return false, fmt.Errorf("safe browsing: responded %d (status=%q message=%q)",
			res.StatusCode, errResp.Error.Status, errResp.Error.Message)
	}

	var findResp findResponse
	if err := json.NewDecoder(res.Body).Decode(&findResp); err != nil {
		return false, fmt.Errorf("safe browsing: decode response: %w", err)
	}

	return len(findResp.Matches) > 0, nil
}
