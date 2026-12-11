package service

import "testing"

// TestBuildUPIURIAmountIsRupees is the test that matters. Every amount in
// this codebase is paise; the UPI `am` field is rupees with two decimals.
// Getting it wrong asks the customer for a hundred times the price and the
// UPI app shows that figure without complaint.
func TestBuildUPIURIAmountIsRupees(t *testing.T) {
	cases := []struct {
		name  string
		paise int
		want  string
	}{
		{"whole rupees", 49900, "499.00"},
		{"order with shipping", 55900, "559.00"},
		{"paise remainder", 49999, "499.99"},
		{"single paisa", 5, "0.05"},
		{"free", 0, "0.00"},
		{"lakh", 15000000, "150000.00"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildUPIURI("utsushi@okhdfcbank", "Utsushi", "UTS-00041", tc.paise)
			want := "upi://pay?pa=utsushi@okhdfcbank&pn=Utsushi&am=" + tc.want +
				"&cu=INR&tn=UTS-00041&tr=UTS-00041"
			if got != want {
				t.Errorf("BuildUPIURI(%d paise)\n got %q\nwant %q", tc.paise, got, want)
			}
		})
	}
}

func TestBuildUPIURIEmptyVPAYieldsEmptyString(t *testing.T) {
	// Same contract as whatsappUrl: an unconfigured shop returns "" and the
	// frontend shows the order number instead of a broken deep link.
	for _, vpa := range []string{"", "   "} {
		if got := BuildUPIURI(vpa, "Utsushi", "UTS-00041", 49900); got != "" {
			t.Errorf("BuildUPIURI(%q) = %q, want empty", vpa, got)
		}
	}
}

func TestBuildUPIURIEncodesPayeeName(t *testing.T) {
	got := BuildUPIURI("utsushi@okhdfcbank", "Utsushi 3D Prints", "UTS-00041", 49900)
	want := "upi://pay?pa=utsushi@okhdfcbank&pn=Utsushi%203D%20Prints&am=499.00" +
		"&cu=INR&tn=UTS-00041&tr=UTS-00041"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
