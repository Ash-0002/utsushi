// Package notify delivers the owner's order alerts as email.
//
// Resend is the provider: one HTTP POST with a bearer token, and a free tier
// of 3,000 mails a month. This shop sends a handful of alerts a week, so the
// free tier is the whole plan rather than a trial of one.
//
// The package is transport only. It knows nothing about orders, money or
// paise: what to say is the order service's business, and getting it said is
// this package's.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultEndpoint is Resend's send-email URL.
const DefaultEndpoint = "https://api.resend.com/emails"

// DefaultTimeout caps a single send. Ten seconds is long for an HTTP API and
// short compared with a goroutine nobody is waiting for: nothing downstream
// of a send depends on it finishing, so the only job of this number is to
// stop a wedged connection living forever.
const DefaultTimeout = 10 * time.Second

// maxProviderMessage caps how much of a failure response is kept for the log
// line. Resend's error bodies are a sentence; anything longer is either a
// proxy's HTML error page or a surprise, and neither belongs in a log.
const maxProviderMessage = 200

// ErrDisabled is returned by Send when no API key is configured.
//
// Callers are expected to check Enabled first and skip the send entirely, so
// seeing this error means a caller asked for something it had been told was
// impossible. It is an error rather than a silent success for exactly that
// reason.
var ErrDisabled = errors.New("notify: email sending is disabled: no API key is configured")

// Message is one alert. The recipient is deliberately absent: there is one
// mailbox that wants these, it is configuration, and the order service has no
// business holding an address.
type Message struct {
	Subject string
	Body    string
}

// Sender delivers alerts to the configured mailbox.
//
// The order service depends on this interface rather than on *Client so that
// a test can supply a sender that counts calls, blocks, or fails on demand --
// and because api.resend.com must never be reached from a test run.
type Sender interface {
	// Enabled reports whether a send would be attempted at all.
	Enabled() bool
	// Send delivers one message. The context governs the whole attempt.
	Send(ctx context.Context, m Message) error
}

// Config is everything the client needs. An empty APIKey leaves the client
// disabled, which is the default state of this feature.
type Config struct {
	APIKey string
	// From and To are the alert's envelope. Both may carry a display name in
	// the "Utsushi <orders@utsushi.in>" form, which Resend accepts.
	From string
	To   string
	// Endpoint overrides DefaultEndpoint. It exists for tests, which point it
	// at an httptest server; nothing reads it from the environment, so a
	// deployment cannot accidentally send the shop's mail somewhere else.
	Endpoint string
	// Timeout overrides DefaultTimeout.
	Timeout time.Duration
	// HTTPClient overrides the default client. Tests that need a transport of
	// their own use it; production leaves it nil.
	HTTPClient *http.Client
}

// Client sends through Resend's HTTP API.
type Client struct {
	apiKey   string
	from     string
	to       string
	endpoint string
	timeout  time.Duration
	http     *http.Client
}

// New builds a client. It never returns nil and never fails: a missing API
// key is not a configuration error here, it is the feature being switched
// off, and the caller learns that from Enabled.
func New(cfg Config) *Client {
	c := &Client{
		apiKey:   strings.TrimSpace(cfg.APIKey),
		from:     strings.TrimSpace(cfg.From),
		to:       strings.TrimSpace(cfg.To),
		endpoint: strings.TrimSpace(cfg.Endpoint),
		timeout:  cfg.Timeout,
		http:     cfg.HTTPClient,
	}
	if c.endpoint == "" {
		c.endpoint = DefaultEndpoint
	}
	if c.timeout <= 0 {
		c.timeout = DefaultTimeout
	}
	if c.http == nil {
		// A client of its own rather than http.DefaultClient: the timeout
		// below belongs to this feature, and the default client is shared
		// process-wide.
		c.http = &http.Client{}
	}
	return c
}

// Enabled reports whether an API key is configured. A nil client is disabled,
// so a service that was handed no notifier at all behaves like one whose
// provider is switched off.
func (c *Client) Enabled() bool {
	return c != nil && c.apiKey != ""
}

// resendRequest is the wire shape of POST /emails. Field order here is the
// field order on the wire, which is what the exactness test asserts on.
type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

// Send posts one message and waits for the provider's answer.
//
// The returned error is a *ProviderError when the provider answered with a
// non-2xx status, and a plain wrapped error when there was no answer at all
// (timeout, DNS, refused connection). Neither carries the API key: the key
// travels in a header, never in the URL, so it cannot appear in a transport
// error, and nothing here copies it into a message.
func (c *Client) Send(ctx context.Context, m Message) error {
	if !c.Enabled() {
		return ErrDisabled
	}

	payload, err := json.Marshal(resendRequest{
		From:    c.from,
		To:      []string{c.to},
		Subject: m.Subject,
		Text:    m.Body,
	})
	if err != nil {
		return fmt.Errorf("notify: encode request: %w", err)
	}

	// The client's own deadline, on top of whatever the caller handed over.
	// The caller's context may well have none: an alert is sent from a
	// goroutine that outlives its request on purpose.
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint,
		bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("notify: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("notify: post to email provider: %w", err)
	}
	defer func() {
		// Drain before closing so the connection can be reused. A shop this
		// size will never notice, but a half-read body is a leak either way.
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}()

	if res.StatusCode < 200 || res.StatusCode > 299 {
		snippet, _ := io.ReadAll(io.LimitReader(res.Body, maxProviderMessage))
		return &ProviderError{
			Status:  res.StatusCode,
			Message: providerMessage(snippet),
		}
	}
	return nil
}

// ProviderError is a non-2xx answer from the provider.
type ProviderError struct {
	Status int
	// Message is the provider's own explanation, trimmed to one line. It is
	// part of the provider's RESPONSE; the request -- which holds the
	// customer's name, phone and the whole email -- is never kept here.
	Message string
}

func (e *ProviderError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("notify: email provider returned HTTP %d", e.Status)
	}
	return fmt.Sprintf("notify: email provider returned HTTP %d: %s", e.Status, e.Message)
}

// StatusOf returns the HTTP status a failed send came back with, or 0 when
// the send never got an answer. The warning log prints it, so "no alert
// arrived" has a first answer without anyone reading the provider dashboard.
func StatusOf(err error) int {
	var pe *ProviderError
	if errors.As(err, &pe) {
		return pe.Status
	}
	return 0
}

// providerMessage pulls the human part out of an error body. Resend answers
// with {"statusCode":422,"message":"...","name":"validation_error"}; anything
// else is passed through as text so an HTML error page from a proxy in front
// of the API is still recognisable in the log.
func providerMessage(body []byte) string {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return ""
	}

	var parsed struct {
		Message string `json:"message"`
		Name    string `json:"name"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Message != "" {
		return oneLine(parsed.Message)
	}
	return oneLine(string(body))
}

// oneLine collapses whitespace so a multi-line body cannot break a log line
// into something that reads like several records.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
