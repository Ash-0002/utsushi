package service

// Test doubles for the order alert: a sender that can be held open mid-send,
// and a log buffer that survives being written from another goroutine.

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/notify"
)

// fakeSender stands in for the Resend client. It can block inside Send, which
// is how a test gets in between "the send has started" and "the request is
// over".
type fakeSender struct {
	enabled bool
	// entered receives the message as each send starts.
	entered chan notify.Message
	// release, when non-nil, holds the send until the test closes it.
	release chan struct{}
	// finished reports what the send saw.
	finished chan sendOutcome
	// err is what Send returns.
	err error

	calls atomic.Int64

	mu       sync.Mutex
	deadline time.Time
	hasDeady bool
}

// sendOutcome is what the fake observed, including the state of its context
// at the point a real client would have been reading from the network.
type sendOutcome struct {
	msg    notify.Message
	ctxErr error
}

func (f *fakeSender) Enabled() bool { return f.enabled }

func (f *fakeSender) Send(ctx context.Context, m notify.Message) error {
	f.calls.Add(1)

	if d, ok := ctx.Deadline(); ok {
		f.mu.Lock()
		f.deadline, f.hasDeady = d, true
		f.mu.Unlock()
	}
	if f.entered != nil {
		f.entered <- m
	}
	if f.release != nil {
		<-f.release
	}
	// Read the context here, after the test has had its chance to cancel the
	// request: this is where a real client would still be mid-request.
	if f.finished != nil {
		f.finished <- sendOutcome{msg: m, ctxErr: ctx.Err()}
	}
	return f.err
}

func (f *fakeSender) lastDeadline() (time.Time, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deadline, f.hasDeady
}

// lockedBuffer collects log output written from another goroutine.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitForLog returns the first line containing message, waiting briefly for
// the goroutine that writes it.
func waitForLog(t *testing.T, logs *lockedBuffer, message string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, line := range strings.Split(logs.String(), "\n") {
			if strings.Contains(line, message) {
				return line
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no log line mentioned %q; logged:\n%s", message, logs.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}
