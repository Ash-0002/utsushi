package testsupport

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// LogRecorder collects what the stack logs so a test can assert on it.
//
// It exists for the order alert, whose whole contract is about things that
// happen after the response has been written: "the send finished" and "the
// send failed, and here is the status" are only observable in the log. The
// records arrive from a goroutine, hence the mutex.
type LogRecorder struct {
	mu    sync.Mutex
	lines []LogLine
}

// LogLine is one record, flattened to strings so an assertion reads plainly.
type LogLine struct {
	Level   slog.Level
	Message string
	Attrs   map[string]string
}

// Attr returns one attribute, or "" when the record does not carry it.
func (l LogLine) Attr(key string) string { return l.Attrs[key] }

// String renders the record the way a failure message wants it.
func (l LogLine) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s", l.Level, l.Message)
	for k, v := range l.Attrs {
		fmt.Fprintf(&b, " %s=%s", k, v)
	}
	return b.String()
}

func NewLogRecorder() *LogRecorder { return &LogRecorder{} }

// Logger returns a logger that writes into the recorder. Debug level, so a
// test sees everything the code chose to say.
func (r *LogRecorder) Logger() *slog.Logger {
	return slog.New(&recordingHandler{rec: r})
}

// Lines returns a copy of what has been recorded so far.
func (r *LogRecorder) Lines() []LogLine {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]LogLine, len(r.lines))
	copy(out, r.lines)
	return out
}

// Wait blocks until a record matches, and fails the test if none does inside
// the timeout. Polling rather than signalling keeps the handler trivial, and
// the alert paths under test finish in milliseconds.
func (r *LogRecorder) Wait(t *testing.T, timeout time.Duration, match func(LogLine) bool) LogLine {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, l := range r.Lines() {
			if match(l) {
				return l
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no log record matched within %s; recorded:\n%s", timeout, r.dump())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// WaitForMessage is the common case: wait for a record with this exact
// message.
func (r *LogRecorder) WaitForMessage(t *testing.T, timeout time.Duration, message string) LogLine {
	t.Helper()
	return r.Wait(t, timeout, func(l LogLine) bool { return l.Message == message })
}

// Find returns the first record with this message, and whether there was one.
func (r *LogRecorder) Find(message string) (LogLine, bool) {
	for _, l := range r.Lines() {
		if l.Message == message {
			return l, true
		}
	}
	return LogLine{}, false
}

// Count returns how many records carry this message. The "logged once, not
// once per order" rule is asserted with it.
func (r *LogRecorder) Count(message string) int {
	n := 0
	for _, l := range r.Lines() {
		if l.Message == message {
			n++
		}
	}
	return n
}

func (r *LogRecorder) dump() string {
	lines := r.Lines()
	if len(lines) == 0 {
		return "  (nothing)"
	}
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, "  %s\n", l)
	}
	return b.String()
}

func (r *LogRecorder) add(l LogLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, l)
}

type recordingHandler struct {
	rec   *LogRecorder
	attrs []slog.Attr
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(_ context.Context, rec slog.Record) error {
	line := LogLine{Level: rec.Level, Message: rec.Message, Attrs: map[string]string{}}
	for _, a := range h.attrs {
		line.Attrs[a.Key] = a.Value.String()
	}
	rec.Attrs(func(a slog.Attr) bool {
		line.Attrs[a.Key] = a.Value.String()
		return true
	})
	h.rec.add(line)
	return nil
}

func (h *recordingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	merged = append(merged, h.attrs...)
	merged = append(merged, attrs...)
	return &recordingHandler{rec: h.rec, attrs: merged}
}

// WithGroup ignores groups: nothing in this codebase logs with one, and a
// recorder that pretended to support them would be untested machinery.
func (h *recordingHandler) WithGroup(string) slog.Handler { return h }
