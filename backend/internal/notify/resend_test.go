package notify

// These tests never touch api.resend.com. Every one of them points the client
// at an httptest server, which is the whole reason Config.Endpoint exists: a
// test run that could reach the real provider would eventually send the owner
// a real email from somebody's laptop.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testAPIKey = "re_test_key_not_a_real_resend_key"

// TestSendPostsTheExactResendPayload pins the wire format.
//
// The body is asserted byte for byte rather than field by field: Resend
// rejects a payload with the wrong shape, and a test that decoded the JSON
// back into a struct would pass just as happily with "to" as a string, which
// the API refuses.
func TestSendPostsTheExactResendPayload(t *testing.T) {
	type capture struct {
		method string
		path   string
		auth   string
		ctype  string
		body   string
	}
	got := make(chan capture, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- capture{
			method: r.Method,
			path:   r.URL.Path,
			auth:   r.Header.Get("Authorization"),
			ctype:  r.Header.Get("Content-Type"),
			body:   string(body),
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"8f1c-4c1e"}`))
	}))
	defer srv.Close()

	client := New(Config{
		APIKey:   testAPIKey,
		From:     "Utsushi <orders@utsushi.test>",
		To:       "owner@utsushi.test",
		Endpoint: srv.URL + "/emails",
	})

	// The money and the order number are the two things that must survive
	// intact: 55900 paise is Rs 559, not Rs 55900 and not Rs 5.59.
	err := client.Send(context.Background(), Message{
		Subject: "New order UTS-00041 - Rs 559",
		Body:    "Order UTS-00041 was just placed.\nTotal: Rs 559\n",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	c := <-got
	if c.method != http.MethodPost {
		t.Errorf("method = %s, want POST", c.method)
	}
	if c.path != "/emails" {
		t.Errorf("path = %s, want /emails", c.path)
	}
	if want := "Bearer " + testAPIKey; c.auth != want {
		t.Errorf("Authorization = %q, want %q", c.auth, want)
	}
	if c.ctype != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", c.ctype)
	}

	// A raw literal, so what stands here is what goes on the wire:
	// encoding/json escapes the angle brackets of a display name, and a
	// newline in the body as a two-character \n.
	const wantBody = `{"from":"Utsushi \u003corders@utsushi.test\u003e",` +
		`"to":["owner@utsushi.test"],` +
		`"subject":"New order UTS-00041 - Rs 559",` +
		`"text":"Order UTS-00041 was just placed.\nTotal: Rs 559\n"}`
	if c.body != wantBody {
		t.Errorf("request body\n got %s\nwant %s", c.body, wantBody)
	}
}

// TestSendReportsTheProviderStatus covers the 500: the caller must be able to
// log what the provider said without reading the response itself.
func TestSendReportsTheProviderStatus(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		wantMessage string
	}{
		{
			name:        "internal error with a json message",
			status:      http.StatusInternalServerError,
			body:        `{"statusCode":500,"message":"Internal server error","name":"application_error"}`,
			wantMessage: "Internal server error",
		},
		{
			name:        "unverified sender domain",
			status:      http.StatusUnprocessableEntity,
			body:        `{"statusCode":422,"message":"The utsushi.test domain is not verified","name":"validation_error"}`,
			wantMessage: "The utsushi.test domain is not verified",
		},
		{
			name:   "a proxy's html page is still readable in a log",
			status: http.StatusBadGateway,
			body:   "<html>\n<head><title>502 Bad Gateway</title></head>\n</html>",
			// Collapsed to one line, so it cannot look like several records.
			wantMessage: "<html> <head><title>502 Bad Gateway</title></head> </html>",
		},
		{
			name:        "empty body",
			status:      http.StatusServiceUnavailable,
			body:        "",
			wantMessage: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := New(Config{
				APIKey:   testAPIKey,
				From:     "orders@utsushi.test",
				To:       "owner@utsushi.test",
				Endpoint: srv.URL,
			})

			err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
			if err == nil {
				t.Fatalf("Send returned nil for HTTP %d", tc.status)
			}

			var pe *ProviderError
			if !errors.As(err, &pe) {
				t.Fatalf("error is %T (%v), want *ProviderError", err, err)
			}
			if pe.Status != tc.status {
				t.Errorf("status = %d, want %d", pe.Status, tc.status)
			}
			if pe.Message != tc.wantMessage {
				t.Errorf("message = %q, want %q", pe.Message, tc.wantMessage)
			}
			if StatusOf(err) != tc.status {
				t.Errorf("StatusOf = %d, want %d", StatusOf(err), tc.status)
			}
			if strings.Contains(err.Error(), testAPIKey) {
				t.Error("the API key appears in the error text")
			}
		})
	}
}

// TestSendTimesOut proves the client gives up on its own rather than waiting
// for a provider that has stopped answering.
func TestSendTimesOut(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release // answer only once the test has finished with the client
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer close(release)

	client := New(Config{
		APIKey:   testAPIKey,
		From:     "orders@utsushi.test",
		To:       "owner@utsushi.test",
		Endpoint: srv.URL,
		Timeout:  50 * time.Millisecond,
	})

	start := time.Now()
	err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Send returned nil against a provider that never answered")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want a deadline exceeded", err)
	}
	// A timeout with no answer is not a status: the log must say 0 rather
	// than invent one.
	if StatusOf(err) != 0 {
		t.Errorf("StatusOf = %d, want 0 for a send that got no answer", StatusOf(err))
	}
	if elapsed > 2*time.Second {
		t.Errorf("Send took %s; the client's own timeout did not fire", elapsed)
	}
	if strings.Contains(err.Error(), testAPIKey) {
		t.Error("the API key appears in the error text")
	}
}

// TestSendHonoursTheCallersContext: the client's timeout is a ceiling, not a
// floor. A caller that cancels is obeyed.
func TestSendHonoursTheCallersContext(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer close(release)

	client := New(Config{
		APIKey: testAPIKey, From: "orders@utsushi.test", To: "owner@utsushi.test",
		Endpoint: srv.URL, Timeout: time.Minute,
	})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	err := client.Send(ctx, Message{Subject: "s", Body: "b"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context canceled", err)
	}
}

// TestDisabledClientMakesNoRequest is the default state of this feature: no
// API key, no HTTP call, nothing to go wrong.
func TestDisabledClientMakesNoRequest(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	for _, key := range []string{"", "   "} {
		client := New(Config{
			APIKey:   key,
			From:     "orders@utsushi.test",
			To:       "owner@utsushi.test",
			Endpoint: srv.URL,
		})
		if client.Enabled() {
			t.Fatalf("Enabled() = true for API key %q", key)
		}
		if err := client.Send(context.Background(), Message{Subject: "s", Body: "b"}); !errors.Is(err, ErrDisabled) {
			t.Errorf("Send error = %v, want ErrDisabled", err)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("provider received %d requests, want 0", n)
	}
}

// TestNilClientIsDisabled: the order service may hold no notifier at all.
func TestNilClientIsDisabled(t *testing.T) {
	var client *Client
	if client.Enabled() {
		t.Error("a nil client reports itself enabled")
	}
	if err := client.Send(context.Background(), Message{}); !errors.Is(err, ErrDisabled) {
		t.Errorf("Send error = %v, want ErrDisabled", err)
	}
}

// TestNewFillsTheDefaults keeps the real endpoint out of the test run while
// still proving it is what an unconfigured client would use.
func TestNewFillsTheDefaults(t *testing.T) {
	client := New(Config{APIKey: testAPIKey})
	if client.endpoint != DefaultEndpoint {
		t.Errorf("endpoint = %q, want %q", client.endpoint, DefaultEndpoint)
	}
	if client.timeout != DefaultTimeout {
		t.Errorf("timeout = %s, want %s", client.timeout, DefaultTimeout)
	}
	if client.http == nil {
		t.Error("http client is nil")
	}
}

// TestProviderMessageIsCapped stops a very long error body from becoming a
// very long log line.
func TestProviderMessageIsCapped(t *testing.T) {
	long := strings.Repeat("x", 5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(long))
	}))
	defer srv.Close()

	client := New(Config{
		APIKey: testAPIKey, From: "orders@utsushi.test", To: "owner@utsushi.test",
		Endpoint: srv.URL,
	})

	err := client.Send(context.Background(), Message{Subject: "s", Body: "b"})
	var pe *ProviderError
	if !errors.As(err, &pe) {
		t.Fatalf("error is %T, want *ProviderError", err)
	}
	if len(pe.Message) > maxProviderMessage {
		t.Errorf("kept %d bytes of the provider's body, want at most %d",
			len(pe.Message), maxProviderMessage)
	}
}
