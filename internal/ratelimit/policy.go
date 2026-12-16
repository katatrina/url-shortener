package ratelimit

import "time"

// Policy allows Limit requests per Window for each key.
type Policy struct {
	Limit  int
	Window time.Duration
}

// Named by what is counted, then by the key.
var (
	// Every API request, then every one that needs a login.
	PolicyRequestPerIP   = Policy{Limit: 600, Window: time.Minute}
	PolicyRequestPerUser = Policy{Limit: 120, Window: time.Minute}

	// Creating, updating and deleting links.
	PolicyLinkWritePerUser = Policy{Limit: 30, Window: time.Minute}

	// Login
	PolicyLoginPerIP    = Policy{Limit: 10, Window: time.Minute}
	PolicyLoginPerEmail = Policy{Limit: 5, Window: time.Minute}

	// Failed logins, counted to decide when login needs a captcha.
	PolicyLoginFailurePerIP    = Policy{Limit: 3, Window: 15 * time.Minute}
	PolicyLoginFailurePerEmail = Policy{Limit: 3, Window: 15 * time.Minute}

	// Returns from Google, each costing a call to it.
	PolicyGoogleLoginPerIP = Policy{Limit: 10, Window: time.Minute}

	PolicySendSignupCodePerIP = Policy{Limit: 10, Window: time.Minute} // SendSignupCode and ResendSignupCode share this limit.
	PolicySignupPerIP         = Policy{Limit: 10, Window: time.Minute}

	// Signup mails actually sent. Kept low: the mail provider allows few mails a day.
	PolicySignupMailPerEmailMinute = Policy{Limit: 1, Window: time.Minute}
	PolicySignupMailPerEmailDay    = Policy{Limit: 5, Window: 24 * time.Hour}
	PolicySignupMailPerIPDay       = Policy{Limit: 10, Window: 24 * time.Hour}
)
