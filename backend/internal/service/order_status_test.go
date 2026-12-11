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
