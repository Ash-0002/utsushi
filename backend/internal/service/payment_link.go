package service

// This file holds the phase 1 payment hand-off: the UPI deep link the
// checkout screen opens. PAYMENTS.md explains why phase 1 is a manual UPI
// transfer confirmed by hand, and why that is the right trade for a shop
// taking a handful of orders a week.

import (
	"fmt"
	"net/url"
	"strings"
)

// BuildUPIURI assembles the standard UPI deep link.
//
// The unit is the trap. Every amount in this codebase is paise, and `am` is
// RUPEES with two decimals: 49900 paise is am=499.00, not am=49900. Getting
// this wrong asks the customer for a hundred times the price, and the UPI app
// will happily show it.
//
// An empty VPA yields an empty string, exactly as an unset shop number
// yields an empty whatsappUrl, so the frontend has one rule for both.
func BuildUPIURI(vpa, payeeName, orderNumber string, totalPaise int) string {
	vpa = strings.TrimSpace(vpa)
	if vpa == "" {
		return ""
	}
	if totalPaise < 0 {
		totalPaise = 0
	}

	var b strings.Builder
	b.WriteString("upi://pay?pa=")
	// The VPA is written as stored: `name@bank` is already URI-safe, and
	// percent-encoding the "@" confuses some UPI apps.
	b.WriteString(vpa)
	b.WriteString("&pn=")
	b.WriteString(upiEscape(payeeName))
	fmt.Fprintf(&b, "&am=%d.%02d", totalPaise/100, totalPaise%100)
	b.WriteString("&cu=INR&tn=")
	b.WriteString(upiEscape(orderNumber))
	b.WriteString("&tr=")
	b.WriteString(upiEscape(orderNumber))
	return b.String()
}

// upiEscape percent-encodes a query value and writes a space as %20 rather
// than "+". A "+" is correct form encoding but several UPI apps render it
// literally, so the payee reads "Utsushi+3D" on the payment screen.
func upiEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(strings.TrimSpace(s)), "+", "%20")
}
