package service

import "testing"

// TestCanTransition pins the state machine from ARCHITECTURE.md §6. The
// rejected cases are the point: an order cannot skip the plate, and nothing
// comes back from delivered or cancelled.
func TestCanTransition(t *testing.T) {
	allowed := [][2]string{
		{"received", "queued"},
		{"received", "cancelled"},
		{"queued", "printing"},
		{"printing", "packed"},
		{"printing", "queued"},
		{"packed", "shipped"},
		{"shipped", "delivered"},
		{"shipped", "cancelled"},
	}
	for _, move := range allowed {
		if !CanTransition(move[0], move[1]) {
			t.Errorf("CanTransition(%q, %q) = false, want true", move[0], move[1])
		}
	}

	rejected := [][2]string{
		{"received", "printing"},  // skips the queue
		{"received", "delivered"}, // skips everything
		{"queued", "cancelled"},   // not drawn in the diagram
		{"packed", "delivered"},   // a courier has to pick it up first
		{"delivered", "shipped"},  // terminal
		{"cancelled", "received"}, // terminal
		{"received", "received"},  // a move to itself is not a move
		{"", "queued"},            // unknown origin
		{"received", "exploded"},  // unknown target
	}
	for _, move := range rejected {
		if CanTransition(move[0], move[1]) {
			t.Errorf("CanTransition(%q, %q) = true, want false", move[0], move[1])
		}
	}
}

func TestAllowedTransitionsNeverNil(t *testing.T) {
	// The admin screen renders these as buttons, so a nil would be a
	// crash in a template rather than an empty row of controls.
	for _, status := range []string{"delivered", "cancelled", "nonsense"} {
		if AllowedTransitions(status) == nil {
			t.Errorf("AllowedTransitions(%q) = nil, want empty slice", status)
		}
	}
}

// TestAllowedTransitionsReturnsACopy is a regression test for a real bug.
//
// AllowedTransitions used to return orderTransitions' own slice. Because that
// map is package-level and shared by every request, a caller that wrote to
// the returned value rewrote the state machine for the whole process: after
// one assignment, received -> queued was refused and received -> whatever the
// caller wrote was permitted. Nothing in order_events would have explained it.
func TestAllowedTransitionsReturnsACopy(t *testing.T) {
	first := AllowedTransitions("received")
	if len(first) == 0 {
		t.Fatal("AllowedTransitions(received) is empty; the fixture is wrong")
	}

	// Mutate what the caller was handed, the way a careless sort or an
	// in-place filter on the admin's button list would.
	first[0] = "MUTATED"
	first = append(first, "ALSO_MUTATED")
	_ = first

	second := AllowedTransitions("received")
	for _, got := range second {
		if got == "MUTATED" || got == "ALSO_MUTATED" {
			t.Fatalf("AllowedTransitions(received) = %v: the caller's write reached the state machine", second)
		}
	}
	if !CanTransition("received", "queued") {
		t.Error("received -> queued is no longer allowed after a caller mutated an earlier result")
	}
	if CanTransition("received", "MUTATED") {
		t.Error("a caller's write created a new legal transition")
	}
}
