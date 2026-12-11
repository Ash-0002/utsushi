package service

// Login lockout, kept separate from auth_service.go because it is the one
// piece of authentication state that does not live in Postgres.

import (
	"sync"
	"time"
)

// failureTracker counts failed logins per account.
//
// Limitation, recorded here rather than discovered later: this lives in
// process memory. A restart forgets every lockout, and if the API ever runs
// as more than one instance each instance counts separately, so the
// effective threshold becomes 10 per instance. That is the same trade-off
// the rate limiter makes (see middleware/ratelimit.go) and the same trigger
// applies — the day a second instance exists, this moves to Postgres.
type failureTracker struct {
	mu       sync.Mutex
	accounts map[string]*failureRecord
}

type failureRecord struct {
	// at holds the timestamp of each failure still inside the window.
	at          []time.Time
	lockedUntil time.Time
}

func newFailureTracker() *failureTracker {
	t := &failureTracker{accounts: make(map[string]*failureRecord)}
	go t.reap()
	return t
}

// lockedFor reports whether the account is locked and for how much longer.
func (t *failureTracker) lockedFor(account string) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	rec, ok := t.accounts[account]
	if !ok {
		return 0, false
	}
	if left := time.Until(rec.lockedUntil); left > 0 {
		return left, true
	}
	return 0, false
}

// record adds a failure and locks the account once the threshold is reached
// inside the window.
//
// Failures are counted for addresses that do not exist as well as for ones
// that do. If only real accounts were tracked, a locked response would
// confirm the address exists, which is exactly what the dummy-hash
// comparison above is there to prevent.
func (t *failureTracker) record(account string) {
	now := time.Now()

	t.mu.Lock()
	defer t.mu.Unlock()

	rec, ok := t.accounts[account]
	if !ok {
		if len(t.accounts) >= maxTrackedAccounts {
			// Table full: stop recording rather than grow without bound. The
			// per-IP rate limit in front of login is still enforcing.
			return
		}
		rec = &failureRecord{}
		t.accounts[account] = rec
	}

	cutoff := now.Add(-lockoutWindow)
	kept := rec.at[:0]
	for _, at := range rec.at {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	rec.at = append(kept, now)

	if len(rec.at) >= lockoutThreshold {
		rec.lockedUntil = now.Add(lockoutDuration)
		rec.at = nil
	}
}

// clear forgets the history for an account after a successful login.
func (t *failureTracker) clear(account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.accounts, account)
}

func (t *failureTracker) reap() {
	for range time.Tick(10 * time.Minute) {
		cutoff := time.Now().Add(-lockoutWindow)
		t.mu.Lock()
		for key, rec := range t.accounts {
			if rec.lockedUntil.After(time.Now()) {
				continue
			}
			if len(rec.at) == 0 || rec.at[len(rec.at)-1].Before(cutoff) {
				delete(t.accounts, key)
			}
		}
		t.mu.Unlock()
	}
}
