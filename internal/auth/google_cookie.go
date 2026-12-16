package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

const (
	googleLoginCookieName = "__Host-googleauth-login"
	googleLoginCookieTTL  = 10 * time.Minute

	// Browsers drop cookies over 4 KB.
	maxGoogleLoginRedirectLength = 2048
)

// googleLoginAttempt is kept in a cookie while the user is at Google.
type googleLoginAttempt struct {
	State        string `json:"state"`
	Nonce        string `json:"nonce"`
	PKCEVerifier string `json:"pkceVerifier"`
	Redirect     string `json:"redirect"` // Frontend path to open after login.
}

func newGoogleLoginAttempt(redirect string) googleLoginAttempt {
	if len(redirect) > maxGoogleLoginRedirectLength {
		redirect = ""
	}

	return googleLoginAttempt{
		State:        rand.Text(),
		Nonce:        rand.Text(),
		PKCEVerifier: oauth2.GenerateVerifier(),
		Redirect:     redirect,
	}
}

func setGoogleLoginCookie(w http.ResponseWriter, attempt googleLoginAttempt) {
	value, _ := json.Marshal(attempt) // only strings, never fails
	http.SetCookie(w, newGoogleLoginCookie(
		base64.RawURLEncoding.EncodeToString(value),
		int(googleLoginCookieTTL.Seconds()),
	))
}

func clearGoogleLoginCookie(w http.ResponseWriter) {
	http.SetCookie(w, newGoogleLoginCookie("", -1))
}

func googleLoginAttemptFromRequest(r *http.Request) (attempt googleLoginAttempt, ok bool) {
	c, err := r.Cookie(googleLoginCookieName)
	if err != nil {
		return googleLoginAttempt{}, false
	}
	value, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return googleLoginAttempt{}, false
	}
	if err := json.Unmarshal(value, &attempt); err != nil || attempt.State == "" {
		return googleLoginAttempt{}, false
	}

	return attempt, true
}

func newGoogleLoginCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     googleLoginCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		// Not Strict: the browser must send it when Google redirects back.
		SameSite: http.SameSiteLaxMode,
	}
}
