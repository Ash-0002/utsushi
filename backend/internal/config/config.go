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

	RevalidateURL    string
	RevalidateSecret string
}

type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PublicBaseURL   string
}

// Enabled reports whether object storage is configured. Upload endpoints
// return 503 rather than panicking when it is not.
func (r R2Config) Enabled() bool {
	return r.AccountID != "" && r.AccessKeyID != "" && r.Bucket != ""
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
		RevalidateURL:    os.Getenv("FRONTEND_REVALIDATE_URL"),
		RevalidateSecret: os.Getenv("FRONTEND_REVALIDATE_SECRET"),
		R2: R2Config{
			AccountID:       os.Getenv("R2_ACCOUNT_ID"),
			AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
			Bucket:          os.Getenv("R2_BUCKET"),
			PublicBaseURL:   strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/"),
		},
		Razorpay: RazorpayConfig{
			KeyID:         os.Getenv("RAZORPAY_KEY_ID"),
			KeySecret:     os.Getenv("RAZORPAY_KEY_SECRET"),
			WebhookSecret: os.Getenv("RAZORPAY_WEBHOOK_SECRET"),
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

	if cfg.IsProduction() && cfg.WhatsAppNumber == "" {
		problems = append(problems, "WHATSAPP_NUMBER is required in production")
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
