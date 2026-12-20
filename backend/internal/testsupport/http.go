package testsupport

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/router"
)

// TestJWTSecret is obviously not a secret: it is 48 bytes of the word "test"
// so a grep for a leaked production key never matches it. config.Load is what
// enforces a real secret in a deployment; this only has to satisfy the
// 32-character floor.
const TestJWTSecret = "test-only-jwt-secret-not-a-real-key-0123456789ab"

// TestWhatsAppNumber is a documentation-range-style placeholder, used only to
// prove the WhatsApp deep link is assembled at all.
const TestWhatsAppNumber = "9000000000"

// TestAdminBaseURL stands in for the admin panel in alert links. Nothing
// resolves it: the assertions are about the string that was built.
const TestAdminBaseURL = "https://admin.example.test/admin"

// Env is one fully wired API: a scratch database and the real router over it.
type Env struct {
	DB     *db.DB
	Engine *gin.Engine
	Config *config.Config
}

// NewEnv builds a complete stack against a fresh database.
//
// A new engine per test is deliberate. The rate limiters in
// internal/middleware are per-handler in-memory counters created when the
// route is registered, and POST /orders allows five calls per ten minutes per
// IP. Sharing one engine across tests would make the sixth order in the
// package fail with 429 for reasons that have nothing to do with the test.
func NewEnv(t *testing.T) *Env {
	t.Helper()
	return NewEnvWithOptions(t, EnvOptions{})
}

// NewEnvWith wires a router over a database the caller already owns, for the
// rare test that wants two engines over one database.
func NewEnvWith(t *testing.T, database *db.DB) *Env {
	t.Helper()
	return newEnv(t, database, EnvOptions{})
}

// EnvOptions tunes the stack a test wires up.
type EnvOptions struct {
	// Config is called on the default config after it is built and before the
	// router is wired. It is the only chance a test has to point a dependency
	// at an httptest server -- the order alert sender, for instance, whose
	// real endpoint must never be called from a test run.
	Config func(*config.Config)
	// Log replaces the discarded logger, for a test whose subject is what the
	// server reports rather than what it answers.
	Log *slog.Logger
}

// NewEnvWithOptions builds a complete stack with the given options.
func NewEnvWithOptions(t *testing.T, opts EnvOptions) *Env {
	t.Helper()
	return newEnv(t, NewDB(t), opts)
}

func newEnv(t *testing.T, database *db.DB, opts EnvOptions) *Env {
	t.Helper()
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		Env:             "development",
		Port:            8080,
		DatabaseURL:     "", // the pool is already open; the router never reads this
		JWTSecret:       TestJWTSecret,
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 720 * time.Hour,
		CORSOrigins:     []string{"http://localhost:3000"},
		WhatsAppNumber:  TestWhatsAppNumber,
		// No API key, so order alerts are off unless a test opts in. The base
		// URL is set anyway so that an alert body built in a test has the link
		// a deployment would have.
		OrderAlert: config.OrderAlertConfig{AdminBaseURL: TestAdminBaseURL},
	}
	if opts.Config != nil {
		opts.Config(cfg)
	}

	// Discard the request log: a passing test should print nothing, and a
	// failing one is explained by its assertion, not by gin's output.
	log := opts.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return &Env{DB: database, Engine: router.New(cfg, database, log), Config: cfg}
}

// Request is one HTTP call into the engine.
type Request struct {
	Method  string
	Path    string
	Body    any
	Headers map[string]string
	Cookies []*http.Cookie
}

// Response is the recorded result, with the envelope already picked apart.
type Response struct {
	Status int
	Header http.Header
	Raw    []byte
	// Data is the "data" member of the success envelope, left as raw JSON so
	// a test can assert on exactly the keys it cares about.
	Data json.RawMessage
	Meta json.RawMessage
	// Error carries the error envelope. Code is empty on success.
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	}
	Cookies []*http.Cookie
}

// Do performs a request against the engine and decodes the envelope.
func (e *Env) Do(t *testing.T, req Request) *Response {
	t.Helper()

	var body io.Reader
	if req.Body != nil {
		switch v := req.Body.(type) {
		case string:
			body = strings.NewReader(v)
		case []byte:
			body = bytes.NewReader(v)
		default:
			encoded, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("encode request body: %v", err)
			}
			body = bytes.NewReader(encoded)
		}
	}

	httpReq := httptest.NewRequest(req.Method, req.Path, body)
	if req.Body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}
	for _, c := range req.Cookies {
		httpReq.AddCookie(c)
	}

	rec := httptest.NewRecorder()
	e.Engine.ServeHTTP(rec, httpReq)

	out := &Response{
		Status:  rec.Code,
		Header:  rec.Header(),
		Raw:     rec.Body.Bytes(),
		Cookies: rec.Result().Cookies(),
	}

	// A body that is not the envelope is not an error here: /health writes
	// its own shape. Tests that care assert on Status and Raw.
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Meta  json.RawMessage `json:"meta"`
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Fields  map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out.Raw, &envelope); err == nil {
		out.Data = envelope.Data
		out.Meta = envelope.Meta
		out.Error = envelope.Error
	}
	return out
}

// DecodeData unmarshals the envelope's data member into dst.
func (r *Response) DecodeData(t *testing.T, dst any) {
	t.Helper()
	if len(r.Data) == 0 {
		t.Fatalf("response carries no data member: status=%d body=%s", r.Status, r.Raw)
	}
	if err := json.Unmarshal(r.Data, dst); err != nil {
		t.Fatalf("decode data: %v (body=%s)", err, r.Raw)
	}
}

// Cookie returns a named cookie from the response, or nil.
func (r *Response) Cookie(name string) *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// ExpectStatus fails with the body attached, which is the difference between
// "got 500, want 201" and knowing why.
func (r *Response) ExpectStatus(t *testing.T, want int) *Response {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status = %d, want %d (body=%s)", r.Status, want, r.Raw)
	}
	return r
}

// ExpectCode asserts the error envelope's code.
func (r *Response) ExpectCode(t *testing.T, want string) *Response {
	t.Helper()
	if r.Error.Code != want {
		t.Fatalf("error code = %q, want %q (status=%d body=%s)",
			r.Error.Code, want, r.Status, r.Raw)
	}
	return r
}

// WithTestStorage is an EnvOptions.Config function that switches uploads on
// with obviously fake keys. The signer never makes a request, so nothing here
// reaches Cloudflare; the tests assert on the URLs it builds.
func WithTestStorage(cfg *config.Config) {
	cfg.R2 = config.R2Config{
		AccountID:       "testaccount",
		AccessKeyID:     "TESTKEYID",
		SecretAccessKey: "test-secret-not-real",
		Bucket:          "test-media",
		PrivateBucket:   "test-private",
		PublicBaseURL:   "https://media.example.test",
	}
}
