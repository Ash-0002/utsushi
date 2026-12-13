// Package validator holds the shared field rules. Each rule lives here once;
// the frontend mirrors these in src/lib/validation.ts and the two must agree.
package validator

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	pincodeRe = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	digitsRe  = regexp.MustCompile(`^[0-9]{10,15}$`)
	slugRe    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	hexRe     = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	uuidRe    = regexp.MustCompile(
		`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// NormalisePhone strips the decoration Indian customers actually type:
// "+91 98765 43210", "098765-43210". It returns digits only, with a leading
// country code or zero removed so the stored value is comparable.
func NormalisePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		return d[2:]
	case len(d) == 11 && strings.HasPrefix(d, "0"):
		return d[1:]
	default:
		return d
	}
}

// IsUUID reports whether s is the canonical 8-4-4-4-12 form.
//
// This is a validation rule and not a nicety. An id that reaches a uuid
// column in any other shape does not match nothing: Postgres refuses the
// parameter and the whole query fails, so an unchecked id from a request body
// is a 500 rather than a field error. Anything that puts a caller-supplied id
// into a query must come through here first.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }

func IsPhone(normalised string) bool { return digitsRe.MatchString(normalised) }
func IsPincode(s string) bool        { return pincodeRe.MatchString(s) }
func IsSlug(s string) bool           { return slugRe.MatchString(s) && len(s) <= 80 }
func IsColourHex(s string) bool      { return hexRe.MatchString(s) }

// InRange checks a rune count, not a byte count: an Indian address with
// Devanagari characters must not fail a length check for being multibyte.
func InRange(s string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= min && n <= max
}

func IsBlank(s string) bool { return strings.TrimSpace(s) == "" }

// Slugify is used when an admin leaves the slug field empty.
func Slugify(name string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteRune('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// MaskPhone renders a phone number for a log line: the last four digits and
// nothing else. SECURITY.md requires it, and the reason is practical as well
// as legal — "…3210" is enough to match a customer against an order while a
// leaked log file is worth nothing.
func MaskPhone(raw string) string {
	d := NormalisePhone(raw)
	if len(d) <= 4 {
		return strings.Repeat("*", len(d))
	}
	return "******" + d[len(d)-4:]
}
