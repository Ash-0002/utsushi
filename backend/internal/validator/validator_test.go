package validator

import "testing"

// TestMaskPhone guards the logging rule in SECURITY.md: a phone number in a
// log line is masked to its last four digits, whatever shape it arrived in.
func TestMaskPhone(t *testing.T) {
	cases := map[string]string{
		"9876543210":      "******3210",
		"+91 98765 43210": "******3210",
		"098765-43210":    "******3210",
		"123":             "***",
		"":                "",
	}
	for in, want := range cases {
		if got := MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}
