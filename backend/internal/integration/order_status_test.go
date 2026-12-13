package integration

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// allStatuses is the vocabulary from the orders_status_check constraint.
var allStatuses = []string{
	"received", "queued", "printing", "packed", "shipped", "delivered", "cancelled",
}

// legalMoves is the state machine as implemented in
// service.orderTransitions. It is written out again here on purpose: a test
// that imported the map would pass for any map, including a wrong one.
//
// Note what is absent: queued -> cancelled. See
// TestQueuedToCancelledIsRefused below, and the report that came with this
// suite — this is behaviour worth a product decision, not a test fix.
var legalMoves = map[string][]string{
	"received":  {"queued", "cancelled"},
	"queued":    {"printing"},
	"printing":  {"packed", "queued"},
	"packed":    {"shipped"},
	"shipped":   {"delivered", "cancelled"},
	"delivered": {},
	"cancelled": {},
}

func isLegal(from, to string) bool {
	for _, allowed := range legalMoves[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// seedOrderAt inserts an order already sitting at the given status, so the
// transition under test is the only move the test performs. Walking the
// machine to reach "shipped" would make a failure at "packed" look like a
// failure of the shipped cases.
func seedOrderAt(t *testing.T, env *testsupport.Env, status string) string {
	t.Helper()
	var id string
	err := env.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise, status)
		VALUES ('Status Test','9876543210','1 Test Road','Noida','UP','201301',
		        49900, 6000, 55900, $1)
		RETURNING id`, status).Scan(&id)
	if err != nil {
		t.Fatalf("seed order at %s: %v", status, err)
	}
	return id
}

// TestOrderStatusTransitionMatrix walks every from/to pair, including the
// moves to self, and asserts the documented answer for each.
//
// A legal move is 200 and writes one order_events row. An illegal move is
// 409 INVALID_TRANSITION and writes nothing: a refused transition that still
// left an audit row would make the timeline lie.
func TestOrderStatusTransitionMatrix(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, from := range allStatuses {
		for _, to := range allStatuses {
			name := from + "_to_" + to
			t.Run(name, func(t *testing.T) {
				id := seedOrderAt(t, env, from)

				res := env.Do(t, admin.AsAdmin(http.MethodPatch,
					"/api/v1/admin/orders/"+id+"/status",
					map[string]any{"to": to, "note": "matrix move"}))

				events := env.CountRows(t, "order_events", "order_id = $1", id)

				if isLegal(from, to) {
					res.ExpectStatus(t, http.StatusOK)

					var stored string
					if err := env.DB.Pool.QueryRow(context.Background(),
						`SELECT status FROM orders WHERE id = $1`, id).Scan(&stored); err != nil {
						t.Fatalf("read status: %v", err)
					}
					if stored != to {
						t.Errorf("stored status = %q, want %q", stored, to)
					}
					if events != 1 {
						t.Errorf("order_events = %d, want 1", events)
					}

					// The audit row has to name both ends of the move, or the
					// timeline cannot be reconstructed.
					var gotFrom, gotTo string
					var createdBy *string
					if err := env.DB.Pool.QueryRow(context.Background(), `
						SELECT from_status, to_status, created_by
						  FROM order_events WHERE order_id = $1`, id).
						Scan(&gotFrom, &gotTo, &createdBy); err != nil {
						t.Fatalf("read event: %v", err)
					}
					if gotFrom != from || gotTo != to {
						t.Errorf("event = %q -> %q, want %q -> %q", gotFrom, gotTo, from, to)
					}
					if createdBy == nil || *createdBy != admin.UserID {
						t.Errorf("event created_by = %v, want the signed-in admin %s",
							createdBy, admin.UserID)
					}
					return
				}

				// Illegal, including every move to self.
				res.ExpectStatus(t, http.StatusConflict)
				res.ExpectCode(t, "INVALID_TRANSITION")

				var stored string
				if err := env.DB.Pool.QueryRow(context.Background(),
					`SELECT status FROM orders WHERE id = $1`, id).Scan(&stored); err != nil {
					t.Fatalf("read status: %v", err)
				}
				if stored != from {
					t.Errorf("status moved to %q on a refused transition, want %q", stored, from)
				}
				if events != 0 {
					t.Errorf("order_events = %d after a refused transition, want 0", events)
				}
			})
		}
	}
}

// TestUnknownStatusIsValidationNotConflict separates "that move is not
// allowed" from "that is not a status". The first is a 409 the admin screen
// recovers from by re-reading allowedTransitions; the second is a bug in the
// caller and must not be dressed up as a state-machine refusal.
func TestUnknownStatusIsValidationNotConflict(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	for _, bad := range []string{"exploded", "", "RECEIVED", "delivered "} {
		res := env.Do(t, admin.AsAdmin(http.MethodPatch,
			"/api/v1/admin/orders/"+id+"/status",
			map[string]any{"to": bad}))
		// "delivered " trims to a real status, and trimming happens before
		// the vocabulary check, so it is a legal-move question, not a 422.
		if bad == "delivered " {
			res.ExpectStatus(t, http.StatusConflict)
			continue
		}
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		res.ExpectCode(t, "VALIDATION_FAILED")
	}
}

// TestQueuedToCancelledIsRefused pins the behaviour as implemented.
//
// A customer who rings up after their order is queued but before it is on the
// plate cannot be cancelled without an SQL update by hand. The state machine
// in ARCHITECTURE.md does not draw the arrow, so the code refuses it and this
// test asserts the refusal rather than the behaviour one might want. Widening
// the machine is a product decision; see the report.
func TestQueuedToCancelledIsRefused(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, from := range []string{"queued", "printing", "packed"} {
		t.Run(from, func(t *testing.T) {
			id := seedOrderAt(t, env, from)
			res := env.Do(t, admin.AsAdmin(http.MethodPatch,
				"/api/v1/admin/orders/"+id+"/status",
				map[string]any{"to": "cancelled"}))
			res.ExpectStatus(t, http.StatusConflict)
			res.ExpectCode(t, "INVALID_TRANSITION")
		})
	}
}

// TestAllowedTransitionsAreReturned proves the admin screen is handed the
// legal moves it should render as buttons, so a stale tab can correct itself
// after a 409.
func TestAllowedTransitionsAreReturned(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "printing")

	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders/"+id, nil))
	res.ExpectStatus(t, http.StatusOK)

	var body struct {
		AllowedTransitions []string `json:"allowedTransitions"`
		Order              struct {
			Status string `json:"status"`
		} `json:"order"`
	}
	res.DecodeData(t, &body)

	got := append([]string(nil), body.AllowedTransitions...)
	want := append([]string(nil), legalMoves["printing"]...)
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("allowedTransitions = %v, want %v", body.AllowedTransitions, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("allowedTransitions = %v, want %v", body.AllowedTransitions, want)
		}
	}
}

// TestConcurrentStatusUpdatesElectOneWinner is the claim in
// order_admin_repo.go that SELECT ... FOR UPDATE makes two admins tapping at
// once safe. It is tested rather than believed.
//
// Eight goroutines all try received -> queued. The first to hold the row lock
// wins; every later one re-reads the row inside its own transaction, sees
// "queued", and is refused because a move to self is not a move. Exactly one
// 200 and exactly one audit row, or the lock is not doing what the comment
// says.
func TestConcurrentStatusUpdatesElectOneWinner(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	const racers = 8
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		statuses []int
		start    = make(chan struct{})
	)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res := env.Do(t, admin.AsAdmin(http.MethodPatch,
				"/api/v1/admin/orders/"+id+"/status",
				map[string]any{"to": "queued"}))
			mu.Lock()
			statuses = append(statuses, res.Status)
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()

	wins, conflicts, other := 0, 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			wins++
		case http.StatusConflict:
			conflicts++
		default:
			other++
		}
	}
	if wins != 1 {
		t.Errorf("200 responses = %d, want exactly 1 (statuses=%v)", wins, statuses)
	}
	if conflicts != racers-1 {
		t.Errorf("409 responses = %d, want %d (statuses=%v)", conflicts, racers-1, statuses)
	}
	if other != 0 {
		t.Errorf("unexpected statuses in %v: a lost race must be a 409, never a 500", statuses)
	}
	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 1 {
		t.Errorf("order_events = %d, want 1: more than one writer committed", n)
	}
}

// TestConcurrentDivergentStatusUpdates is the harder version: two admins pick
// different legal moves from the same state. Whichever lands first makes the
// other illegal, so exactly one must win and the order must end at that one's
// target — never at some blend of the two.
func TestConcurrentDivergentStatusUpdates(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	targets := []string{"queued", "cancelled"}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners []string
		codes   []int
		start   = make(chan struct{})
	)
	for _, to := range targets {
		wg.Add(1)
		go func(to string) {
			defer wg.Done()
			<-start
			res := env.Do(t, admin.AsAdmin(http.MethodPatch,
				"/api/v1/admin/orders/"+id+"/status",
				map[string]any{"to": to}))
			mu.Lock()
			codes = append(codes, res.Status)
			if res.Status == http.StatusOK {
				winners = append(winners, to)
			}
			mu.Unlock()
		}(to)
	}
	close(start)
	wg.Wait()

	if len(winners) != 1 {
		t.Fatalf("winners = %v, want exactly one (statuses=%v)", winners, codes)
	}
	var stored string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT status FROM orders WHERE id = $1`, id).Scan(&stored); err != nil {
		t.Fatalf("read status: %v", err)
	}
	if stored != winners[0] {
		t.Errorf("stored status = %q, want the winner's target %q", stored, winners[0])
	}
	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 1 {
		t.Errorf("order_events = %d, want 1", n)
	}
}

// TestStatusRequiresAuthentication keeps the guard honest: the status route
// must be unreachable without a session, whatever the body says.
func TestStatusRequiresAuthentication(t *testing.T) {
	env := testsupport.NewEnv(t)
	id := seedOrderAt(t, env, "received")

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPatch,
		Path:   "/api/v1/admin/orders/" + id + "/status",
		Body:   map[string]any{"to": "queued"},
	})
	res.ExpectStatus(t, http.StatusUnauthorized)
	res.ExpectCode(t, "UNAUTHENTICATED")

	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 0 {
		t.Errorf("order_events = %d, want 0", n)
	}
}
