package service

import "testing"

func TestNormaliseSource(t *testing.T) {
	good := map[string]string{
		"Instagram":                      "instagram",
		"  WhatsApp  ":                   "whatsapp",
		"nobroker   hood":                "nobroker hood",
		"flea-market 2":                  "flea-market 2",
		"a":                              "a",
		"123456789012345678901234567890": "123456789012345678901234567890",
	}
	for in, want := range good {
		got, ok := normaliseSource(in)
		if !ok || got != want {
			t.Errorf("normaliseSource(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}

	for _, in := range []string{
		"", "   ", "insta_gram", "insta!", "reels\nday", "का", "<b>x</b>",
		"1234567890123456789012345678901", // 31 characters
	} {
		if got, ok := normaliseSource(in); ok {
			t.Errorf("normaliseSource(%q) = (%q, true), want it refused", in, got)
		}
	}
}

// TestCheckPaymentNeedsAReferenceForPaid pins the one rule that the mark-paid
// endpoint and a hand-entered order share.
func TestCheckPaymentNeedsAReferenceForPaid(t *testing.T) {
	fields := map[string]string{}
	checkPayment("paid", "", fields)
	if fields["paymentRef"] == "" {
		t.Error("paid with no reference was accepted")
	}

	fields = map[string]string{}
	checkPayment("paid", "UPI-123", fields)
	checkPayment("pending", "", fields)
	if len(fields) != 0 {
		t.Errorf("valid payments were refused: %v", fields)
	}

	fields = map[string]string{}
	checkPayment("half-paid", "", fields)
	if fields["paymentStatus"] == "" {
		t.Error("an unknown payment status was accepted")
	}
}
