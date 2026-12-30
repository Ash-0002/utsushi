// Package config loads and validates every setting the API needs.
//
// The rule here is fail fast: if a required value is missing or malformed the
// process refuses to start. There is no insecure fallback, and no secret has a
// default in code.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env  string
	Port int

	DatabaseURL string

	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	CORSOrigins []string

	WhatsAppNumber string

	R2 R2Config

	Razorpay RazorpayConfig

	// PayU is online payment by UPI. Off until PAYU_KEY and PAYU_SALT are set,
	// and every order still works without it: the manual UPI hand-off stays.
	PayU PayUConfig

	OrderAlert OrderAlertConfig

	// SiteProxySecret is shared with the storefront when it runs on another host
	// (Amplify) and passes API calls on. See middleware.SiteProxy.
	SiteProxySecret  string
	RevalidateURL    string
	RevalidateSecret string

	// TrustedProxyHops is how many proxies sit between the internet and this
	// process, each appending the address it saw to X-Forwarded-For. 0 (the
	// default, and right for local development) means the TCP peer is the
	// client. On Render it is 1. See docs/DEPLOY.md before changing it: too
	// small lumps every visitor into one rate-limit bucket, too large lets a
	// client choose its own address.
	TrustedProxyHops int

	// FrontendUpstream, when set, makes this process the public front door:
	// anything that is not an API path is passed to the Next.js server at
	// this address. It exists so the site and the API share one origin, which
	// is what lets the admin login cookie work with no custom domain.
	FrontendUpstream string
}

type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	// PrivateBucket holds customer files and must not have public access.
	// Optional: when empty, customer files fall back to Bucket.
	PrivateBucket string
	PublicBaseURL string
	// Endpoint is for local development against a stand-in server. Empty
	// means Cloudflare.
	Endpoint string
}

// Enabled reports whether object storage is configured. Upload endpoints
// return 503 rather than panicking when it is not.
func (r R2Config) Enabled() bool {
	return r.AccountID != "" && r.AccessKeyID != "" &&
		r.SecretAccessKey != "" && r.Bucket != ""
}

type RazorpayConfig struct {
	KeyID         string
	KeySecret     string
	WebhookSecret string
}

// Enabled reports whether payments are live. While false the payment routes
// answer 501, which lets the frontend be built against them ahead of time.
func (r RazorpayConfig) Enabled() bool {
	return r.KeyID != "" && r.KeySecret != ""
}

// PayUConfig is the PayU Hosted Checkout account, and the two public
// addresses PayU needs to find us again.
//
// The key and salt are the on/off switch for the whole feature, the same way
// RESEND_API_KEY is for order alerts. The salt is a secret: it signs every
// payment and every answer, so it lives only in backend/.env or the hosting
// dashboard, and nothing here ever prints it.
type PayUConfig struct {
	Key  string
	Salt string
	// Live is PAYU_MODE=live. The default, test, uses PayU's test servers,
	// where no real money moves and the test key works.
	Live bool
	// UPIOnly (the default) shows only UPI on PayU's page. UPI is the one
	// method with no per-payment fee on small orders; cards cost about 2% plus
	// GST. PAYU_METHODS=all turns this off.
	UPIOnly bool
	// SiteURL is the storefront the customer lands on afterwards.
	SiteURL string
	// APIURL is this API as the customer's browser and PayU reach it. PayU
	// posts the payment result there, so it must be a public address.
	APIURL string

	// PaymentURL and VerifyURL override PayU's own addresses. They are not
	// read from the environment: a test points them at an httptest server.
	PaymentURL string
	VerifyURL  string
}

// Enabled reports whether online payment is switched on.
func (p PayUConfig) Enabled() bool { return p.Key != "" && p.Salt != "" }

// ReturnURL is where PayU sends the customer's browser with the result.
func (p PayUConfig) ReturnURL() string { return p.APIURL + "/api/v1/payments/payu/return" }

// defaultAdminBaseURL matches the frontend in development, where the admin
// panel is served from /admin by the same Next app as the shop.
const defaultAdminBaseURL = "http://localhost:3000/admin"

// OrderAlertConfig is the owner's "an order just came in" email.
type OrderAlertConfig struct {
	// APIKey is the Resend key. It is the on/off switch for the whole
	// feature: without it nothing is sent and no order is affected.
	APIKey string
	// To is the mailbox that wants the alerts -- the owner's.
	To string
	// From must be an address on a domain verified with the provider.
	From string
	// AdminBaseURL is the admin panel's base. The alert links to
	// <AdminBaseURL>/orders/<id>, which is the route the panel serves.
	AdminBaseURL string
	// Endpoint and Timeout are not read from the environment. They exist so a
	// test can point the sender at an httptest server with a short deadline;
	// an empty Endpoint means the provider's real one.
	Endpoint string
	Timeout  time.Duration
}

// Enabled reports whether order alerts will be sent. False is the default and
// the safe state: checkout behaves exactly as it did before this feature.
func (o OrderAlertConfig) Enabled() bool { return o.APIKey != "" }

func (c Config) IsProduction() bool { return c.Env == "production" }

// LoadDotEnv reads a .env file into the process environment when one exists.
//
// Real environment variables always win: a value already set is never
// overwritten, so a deployed container ignores a .env that shipped by
// accident. A missing file is not an error, because production sets real
// variables instead.
//
// It walks up from the working directory so `go run ./cmd/api` and
// `go run ./cmd/migrate` both find backend/.env without being run from there.
func LoadDotEnv() error {
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	for i := 0; i < 4; i++ {
		candidate := filepath.Join(dir, ".env")
		if _, err := os.Stat(candidate); err == nil {
			return godotenv.Load(candidate)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", candidate, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil
}

// Load reads configuration from the environment, after pulling in a .env file
// if one is present. The returned error names every problem at once, so a
// misconfigured deploy is fixed in one pass instead of one restart per
// missing variable.
func Load() (*Config, error) {
	if err := LoadDotEnv(); err != nil {
		return nil, err
	}

	var problems []string

	cfg := &Config{
		Env:              envOr("APP_ENV", "development"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		WhatsAppNumber:   os.Getenv("WHATSAPP_NUMBER"),
		SiteProxySecret:  strings.TrimSpace(os.Getenv("SITE_PROXY_SECRET")),
		RevalidateURL:    os.Getenv("FRONTEND_REVALIDATE_URL"),
		RevalidateSecret: os.Getenv("FRONTEND_REVALIDATE_SECRET"),
		R2: R2Config{
			AccountID:       os.Getenv("R2_ACCOUNT_ID"),
			AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
			Bucket:          strings.TrimSpace(os.Getenv("R2_BUCKET")),
			PrivateBucket:   strings.TrimSpace(os.Getenv("R2_PRIVATE_BUCKET")),
			Endpoint:        strings.TrimSpace(os.Getenv("R2_ENDPOINT")),
			PublicBaseURL:   strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/"),
		},
		Razorpay: RazorpayConfig{
			KeyID:         os.Getenv("RAZORPAY_KEY_ID"),
			KeySecret:     os.Getenv("RAZORPAY_KEY_SECRET"),
			WebhookSecret: os.Getenv("RAZORPAY_WEBHOOK_SECRET"),
		},
		OrderAlert: OrderAlertConfig{
			APIKey:       strings.TrimSpace(os.Getenv("RESEND_API_KEY")),
			To:           strings.TrimSpace(os.Getenv("ORDER_ALERT_TO")),
			From:         strings.TrimSpace(os.Getenv("ORDER_ALERT_FROM")),
			AdminBaseURL: strings.TrimRight(envOr("ADMIN_BASE_URL", defaultAdminBaseURL), "/"),
		},
	}

	if cfg.Env != "development" && cfg.Env != "production" {
		problems = append(problems, `APP_ENV must be "development" or "production"`)
	}

	port, err := strconv.Atoi(envOr("PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, "PORT must be a number between 1 and 65535")
	}
	cfg.Port = port

	if cfg.DatabaseURL == "" {
		problems = append(problems, "DATABASE_URL is required")
	}

	// 32 bytes is the smallest secret worth having for HS256.
	if len(cfg.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET is required and must be at least 32 characters")
	}

	if cfg.AccessTokenTTL, err = durationOr("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		problems = append(problems, "ACCESS_TOKEN_TTL "+err.Error())
	}
	if cfg.RefreshTokenTTL, err = durationOr("REFRESH_TOKEN_TTL", 720*time.Hour); err != nil {
		problems = append(problems, "REFRESH_TOKEN_TTL "+err.Error())
	}

	// Both loopback spellings by default: a browser treats localhost and
	// 127.0.0.1 as different origins, and losing an afternoon to that in
	// development teaches nothing. Production must still set this
	// explicitly, and the check below refuses a wildcard either way.
	cfg.CORSOrigins = splitAndTrim(envOr("CORS_ORIGINS",
		"http://localhost:3000,http://127.0.0.1:3000"))
	if len(cfg.CORSOrigins) == 0 {
		problems = append(problems, "CORS_ORIGINS must list at least one origin")
	}
	for _, o := range cfg.CORSOrigins {
		if o == "*" {
			problems = append(problems, `CORS_ORIGINS must not contain "*": credentials are sent with admin requests`)
		}
	}

	if n := len(cfg.SiteProxySecret); n > 0 && n < 32 {
		problems = append(problems, "SITE_PROXY_SECRET must be at least 32 characters")
	}

	hops, err := strconv.Atoi(envOr("TRUSTED_PROXY_HOPS", "0"))
	if err != nil || hops < 0 || hops > 3 {
		problems = append(problems, "TRUSTED_PROXY_HOPS must be a whole number from 0 to 3")
	}
	cfg.TrustedProxyHops = hops

	cfg.FrontendUpstream = strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_UPSTREAM")), "/")
	if cfg.FrontendUpstream != "" && !isAbsoluteHTTPURL(cfg.FrontendUpstream) {
		problems = append(problems,
			`FRONTEND_UPSTREAM must be an absolute http(s) URL, such as "http://127.0.0.1:3000"`)
	}

	if cfg.IsProduction() && cfg.WhatsAppNumber == "" {
		problems = append(problems, "WHATSAPP_NUMBER is required in production")
	}

	// PayU. Both halves of the credential or neither: a key with no salt
	// would start fine and then fail every checkout with a signature error.
	payuMode := strings.ToLower(envOr("PAYU_MODE", "test"))
	payuMethods := strings.ToLower(envOr("PAYU_METHODS", "upi"))
	cfg.PayU = PayUConfig{
		Key:     strings.TrimSpace(os.Getenv("PAYU_KEY")),
		Salt:    strings.TrimSpace(os.Getenv("PAYU_SALT")),
		Live:    payuMode == "live",
		UPIOnly: payuMethods != "all",
		SiteURL: strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_SITE_URL")), "/"),
		APIURL:  strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_API_URL")), "/"),
	}
	if (cfg.PayU.Key == "") != (cfg.PayU.Salt == "") {
		problems = append(problems, "PAYU_KEY and PAYU_SALT must be set together")
	}
	if payuMode != "test" && payuMode != "live" {
		problems = append(problems, `PAYU_MODE must be "test" or "live"`)
	}
	if payuMethods != "upi" && payuMethods != "all" {
		problems = append(problems, `PAYU_METHODS must be "upi" or "all"`)
	}
	if cfg.PayU.Enabled() {
		// Where the customer lands afterwards, and where PayU posts to. On one
		// host, or behind a storefront that passes API calls on, these are the same address, so the API
		// address defaults to the site's; in development the API is its own
		// port.
		if cfg.PayU.SiteURL == "" {
			if cfg.IsProduction() {
				problems = append(problems,
					"PUBLIC_SITE_URL is required in production when PAYU_KEY is set: PayU sends the customer back there")
			}
			cfg.PayU.SiteURL = "http://localhost:3000"
		}
		if cfg.PayU.APIURL == "" {
			if cfg.FrontendUpstream != "" || cfg.SiteProxySecret != "" {
				cfg.PayU.APIURL = cfg.PayU.SiteURL
			} else {
				cfg.PayU.APIURL = fmt.Sprintf("http://localhost:%d", cfg.Port)
			}
		}
		// A slice, not a map: the problems are printed, and a restart that
		// shuffles their order makes two runs of the same mistake look
		// different.
		for _, u := range []struct{ name, value string }{
			{"PUBLIC_SITE_URL", cfg.PayU.SiteURL},
			{"PUBLIC_API_URL", cfg.PayU.APIURL},
		} {
			switch {
			case !isAbsoluteHTTPURL(u.value):
				problems = append(problems, u.name+` must be an absolute http(s) URL, such as "https://utsushi.onrender.com"`)
			case (cfg.IsProduction() || cfg.PayU.Live) && !strings.HasPrefix(u.value, "https://"):
				problems = append(problems, u.name+" must be https:// in production or live mode: PayU will not return customers to plain http")
			}
		}
	}

	// A half-configured alert is worse than no alert: the server starts, every
	// order looks fine, and the owner only finds out that nothing was ever
	// sent by missing an order. So a key with no recipient refuses to boot.
	if cfg.OrderAlert.Enabled() {
		switch {
		case cfg.OrderAlert.To == "":
			problems = append(problems,
				"ORDER_ALERT_TO is required when RESEND_API_KEY is set: an alert with no recipient never sends")
		case !looksLikeEmailAddress(cfg.OrderAlert.To):
			problems = append(problems,
				`ORDER_ALERT_TO must be an email address, such as "owner@utsushi.in"`)
		}
		switch {
		case cfg.OrderAlert.From == "":
			problems = append(problems,
				"ORDER_ALERT_FROM is required when RESEND_API_KEY is set: Resend rejects a send with no sender")
		case !looksLikeEmailAddress(cfg.OrderAlert.From):
			problems = append(problems,
				`ORDER_ALERT_FROM must be an email address on a domain verified with Resend, such as "Utsushi <orders@utsushi.in>"`)
		}
		if !isAbsoluteHTTPURL(cfg.OrderAlert.AdminBaseURL) {
			problems = append(problems,
				`ADMIN_BASE_URL must be an absolute http(s) URL, such as "https://utsushi.in/admin": the alert links to the order there`)
		}
	}

	if len(problems) > 0 {
		hint := ""
		if !dotEnvFound() {
			hint = "\n\nNo .env file was found. From the backend directory:\n" +
				"  cp .env.example .env\n" +
				"  # then set DATABASE_URL, and set JWT_SECRET to: openssl rand -base64 48"
		}
		return nil, fmt.Errorf("invalid configuration:\n  - %s%s",
			strings.Join(problems, "\n  - "), hint)
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func durationOr(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("must be a duration such as 15m or 720h")
	}
	if d <= 0 {
		return 0, fmt.Errorf("must be positive")
	}
	return d, nil
}

func splitAndTrim(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// looksLikeEmailAddress is a sanity check, not a validator: the provider
// decides what it will accept, and the only job here is to catch the obvious
// mistakes -- a name with no address, a stray comma, a missing domain -- while
// the process can still refuse to start. The "Utsushi <orders@utsushi.in>"
// form is allowed because Resend accepts it for From.
func looksLikeEmailAddress(raw string) bool {
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	at := strings.LastIndexByte(addr.Address, '@')
	if at <= 0 {
		return false
	}
	// net/mail is happy with "owner@localhost"; a public mailbox has a dot.
	domain := addr.Address[at+1:]
	return strings.Contains(domain, ".") &&
		!strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

// isAbsoluteHTTPURL reports whether s is a link that would work in an email.
// A relative path renders as text in a mail client, which is the failure this
// catches at boot rather than in the owner's inbox.
func isAbsoluteHTTPURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// dotEnvFound reports whether a .env exists near the working directory. It is
// used only to decide whether to print the setup hint.
func dotEnvFound() bool {
	dir, err := os.Getwd()
	if err != nil {
		return false
	}
	for i := 0; i < 4; i++ {
		if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	return false
}
