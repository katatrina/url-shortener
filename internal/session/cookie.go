package session

import (
	"net/http"
	"time"
)

// __Host- requires Secure, Path=/ and no Domain, pinning the cookie to the API host.
// Browsers accept Secure cookies on http://localhost, so local dev needs no special case.
const cookieName = "__Host-session"

func SetCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, newCookie(token, int(time.Until(expiresAt).Seconds())))
}

func ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, newCookie("", -1))
}

func TokenFromRequest(r *http.Request) (string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return "", false
	}

	return c.Value, true
}

func newCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}
