package ratelimit

import "time"

// Policy allows Limit requests per Window for each key.
type Policy struct {
	Name   string
	Limit  int
	Window time.Duration
}

var (
	PolicyIPFuse     = Policy{Name: "ip-fuse", Limit: 600, Window: time.Minute}
	PolicyLoginIP    = Policy{Name: "login-ip", Limit: 10, Window: time.Minute}
	PolicyLoginEmail = Policy{Name: "login-email", Limit: 5, Window: time.Minute}
	PolicySignupIP   = Policy{Name: "signup-ip", Limit: 5, Window: time.Hour}
	PolicyUser       = Policy{Name: "user", Limit: 120, Window: time.Minute}
	PolicyLinkWrite  = Policy{Name: "link-write", Limit: 30, Window: time.Minute}

	// Failed logins, counted to decide when login needs a captcha.
	PolicyLoginFailureIP    = Policy{Name: "login-failure-ip", Limit: 3, Window: 15 * time.Minute}
	PolicyLoginFailureEmail = Policy{Name: "login-failure-email", Limit: 3, Window: 15 * time.Minute}
)
