package integration

import (
	"net/url"
	"strconv"
	"strings"
)

// itoa keeps the settings maps in the money tests readable. Settings are
// stored as TEXT, so every numeric value has to cross as a string.
func itoa(n int) string { return strconv.Itoa(n) }

// containsAll reports whether haystack contains every needle. Used to assert
// on a Postgres error message without pinning its exact wording, which varies
// between server versions.
func containsAll(haystack string, needles ...string) bool {
	for _, n := range needles {
		if !strings.Contains(haystack, n) {
			return false
		}
	}
	return true
}

// urlQueryEscape keeps the search table in admin_orders_test readable: the
// phone forms under test contain "+" and spaces, which must survive the query
// string intact or the test would be asserting on a different input.
func urlQueryEscape(s string) string { return url.QueryEscape(s) }

// repeat builds an over-long string for a length-limit assertion.
func repeat(s string, n int) string { return strings.Repeat(s, n) }
