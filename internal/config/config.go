package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Environment string

const (
	EnvLocal Environment = "local"
	EnvProd  Environment = "prod"
)

func (e Environment) IsValid() bool {
	switch e {
	case EnvLocal, EnvProd:
		return true
	}

	return false
}

func (e Environment) IsProd() bool {
	return e == EnvProd
}

type Config struct {
	Env         Environment   `env:"ENV,notEmpty"`
	DatabaseURL string        `env:"DATABASE_URL,notEmpty"`
	LogLevel    string        `env:"LOG_LEVEL,notEmpty"`
	SessionTTL  time.Duration `env:"SESSION_TTL" envDefault:"168h"`

	// ShortURLBase is the public origin short links are built on (scheme + host,
	// no trailing path), e.g. "https://short.example".
	ShortURLBase   string   `env:"SHORT_URL_BASE,notEmpty"`
	AllowedOrigins []string `env:"ALLOWED_ORIGINS,notEmpty"`

	// RedirectHost is the bare host used to match incoming requests against the
	// redirect service. Configured separately from ShortURLBase; keep the two in
	// sync (the host here must equal the host in SHORT_URL_BASE).
	RedirectHost string `env:"REDIRECT_HOST,notEmpty"`

	// FrontendURL is the frontend's origin, e.g. "https://app.example". The redirect host's
	// pages link to it, its root path redirects there, and captcha tokens must come from its host.
	FrontendURL string `env:"FRONTEND_URL,notEmpty"`

	// TrustedPlatform names the header the hosting platform's edge proxy sets
	// with the real client IP (e.g. "Fly-Client-IP" on Fly.io). When set, Gin
	// reads ClientIP from it instead of the client-spoofable X-Forwarded-For
	// chain. Left empty in local/dev where no trusted proxy sits in front.
	TrustedPlatform string `env:"TRUSTED_PLATFORM"`

	// MaxLinksPerUser caps how many links a single user may own. It's an
	// abuse fuse for a public, billing-free service, not a product tier.
	// Defaulted (not required) because it's a policy knob with an obvious
	// sane value — a missing value shouldn't stop the app from booting.
	MaxLinksPerUser int `env:"MAX_LINKS_PER_USER" envDefault:"10"`

	// SafeBrowsingAPIKey is for the Google Safe Browsing check on new links.
	SafeBrowsingAPIKey string `env:"SAFE_BROWSING_API_KEY,notEmpty"`

	// TurnstileSecretKey verifies captcha tokens on signup and suspicious logins.
	// Local uses Cloudflare's always-pass test secret.
	TurnstileSecretKey string `env:"TURNSTILE_SECRET_KEY,notEmpty"`

	// Google login. GoogleRedirectURL is this API's /auth/google/callback and must
	// be listed in the Google Cloud console exactly as written here.
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID,notEmpty"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET,notEmpty"`
	GoogleRedirectURL  string `env:"GOOGLE_REDIRECT_URL,notEmpty"`

	// MailProvider picks how mails go out: "log" writes them to the log (local
	// only), "resend" sends them through Resend with MailAPIKey and MailFrom.
	MailProvider MailProvider `env:"MAIL_PROVIDER" envDefault:"log"`
	MailAPIKey   string       `env:"MAIL_API_KEY"`
	MailFrom     string       `env:"MAIL_FROM"`
}

type MailProvider string

const (
	MailProviderLog    MailProvider = "log"
	MailProviderResend MailProvider = "resend"
)

func (c *Config) Validate() error {
	if !c.Env.IsValid() {
		return fmt.Errorf("invalid ENV %q (must be 'local' or 'prod')", c.Env)
	}

	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid LOG_LEVEL %q", c.LogLevel)
	}

	if c.SessionTTL <= 0 {
		return fmt.Errorf("SESSION_TTL must be positive, got %s", c.SessionTTL)
	}

	if c.MaxLinksPerUser < 1 {
		return fmt.Errorf("MAX_LINKS_PER_USER must be >= 1, got %d", c.MaxLinksPerUser)
	}

	// url.Parse accepts "app.example" with an empty host, so check the parts.
	frontendURL, err := url.Parse(c.FrontendURL)
	if err != nil || (frontendURL.Scheme != "http" && frontendURL.Scheme != "https") || frontendURL.Host == "" {
		return fmt.Errorf("invalid FRONTEND_URL %q (must be an http(s) origin)", c.FrontendURL)
	}

	switch c.MailProvider {
	case MailProviderLog:
		// The log sender writes addresses and codes to the log.
		if c.Env.IsProd() {
			return fmt.Errorf("MAIL_PROVIDER %q is not allowed in prod", c.MailProvider)
		}
	case MailProviderResend:
		if c.MailAPIKey == "" || c.MailFrom == "" {
			return fmt.Errorf("MAIL_PROVIDER %q needs MAIL_API_KEY and MAIL_FROM", c.MailProvider)
		}
	default:
		return fmt.Errorf("invalid MAIL_PROVIDER %q (must be 'log' or 'resend')", c.MailProvider)
	}

	return nil
}

// FrontendHostname returns the host of FrontendURL, without the port.
func (c *Config) FrontendHostname() string {
	frontendURL, _ := url.Parse(c.FrontendURL) // checked in Validate
	return frontendURL.Hostname()
}

func Load() (*Config, error) {
	if _, err := os.Stat(".env"); err == nil {
		if err := godotenv.Load(); err != nil {
			return nil, err
		}
	}

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) Log() {
	slog.Info("config loaded",
		slog.String("ENV", string(c.Env)),
		slog.String("LOG_LEVEL", c.LogLevel),
		slog.String("SHORT_URL_BASE", c.ShortURLBase),
		slog.String("REDIRECT_HOST", c.RedirectHost),
		slog.String("FRONTEND_URL", c.FrontendURL),
		slog.String("TRUSTED_PLATFORM", c.TrustedPlatform),
		slog.Any("ALLOWED_ORIGINS", c.AllowedOrigins),
		slog.Duration("SESSION_TTL", c.SessionTTL),
		slog.Int("MAX_LINKS_PER_USER", c.MaxLinksPerUser),
		slog.Bool("TURNSTILE_SECRET_SET", c.TurnstileSecretKey != ""),
		slog.String("GOOGLE_CLIENT_ID", c.GoogleClientID),
		slog.String("GOOGLE_REDIRECT_URL", c.GoogleRedirectURL),
		slog.String("MAIL_PROVIDER", string(c.MailProvider)),
		slog.String("MAIL_FROM", c.MailFrom),
	)
}
