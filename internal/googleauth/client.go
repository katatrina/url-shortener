// Package googleauth signs users in with their Google account.
package googleauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

const (
	issuer  = "https://accounts.google.com"
	jwksURL = "https://www.googleapis.com/oauth2/v3/certs"
)

// Identity is the Google account behind a verified ID token.
type Identity struct {
	Subject       string `json:"sub"` // Never changes, unlike the email.
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	HostedDomain  string `json:"hd"` // Set only for Google Workspace accounts.
	Name          string `json:"name"`
}

// OwnsEmail reports whether Google itself manages the email. For any other
// address, the mailbox may have changed hands since Google verified it.
func (i Identity) OwnsEmail() bool {
	return i.EmailVerified &&
		(i.HostedDomain != "" || strings.HasSuffix(strings.ToLower(i.Email), "@gmail.com"))
}

type Client struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	httpClient *http.Client
}

func NewClient(clientID, clientSecret, redirectURL string) *Client {
	httpClient := &http.Client{Timeout: 10 * time.Second}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), httpClient), jwksURL)

	return &Client{
		oauth: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Endpoint:     endpoints.Google,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier:   oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: clientID}),
		httpClient: httpClient,
	}
}

// AuthURL is the Google page where the user picks an account.
func (c *Client) AuthURL(state, nonce, pkceVerifier string) string {
	return c.oauth.AuthCodeURL(state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(pkceVerifier),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
}

// Exchange trades the code from the callback for the user's verified identity.
func (c *Client) Exchange(ctx context.Context, code, nonce, pkceVerifier string) (Identity, error) {
	ctx = oidc.ClientContext(ctx, c.httpClient)

	token, err := c.oauth.Exchange(ctx, code, oauth2.VerifierOption(pkceVerifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange code: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("no id_token in token response")
	}

	idToken, err := c.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id token: %w", err)
	}
	if idToken.Nonce != nonce {
		return Identity{}, errors.New("id token nonce mismatch")
	}

	var identity Identity
	if err := idToken.Claims(&identity); err != nil {
		return Identity{}, fmt.Errorf("decode id token claims: %w", err)
	}

	return identity, nil
}
