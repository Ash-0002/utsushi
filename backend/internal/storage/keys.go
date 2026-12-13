package storage

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"time"
)

// NewKey returns purpose/yyyy/mm/<32 hex>.<ext>. The random part is 128 bits
// from crypto/rand, so a key cannot be guessed, and a changed image is a new
// key, which is what makes year-long caching safe.
func NewKey(purpose, ext string, now time.Time) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return purpose + "/" + now.UTC().Format("2006/01") + "/" + hex.EncodeToString(b[:]) + "." + ext, nil
}

var (
	quoteModelKey = regexp.MustCompile(`^quote/\d{4}/\d{2}/[0-9a-f]{32}\.(stl|3mf|step|stp)$`)
	quoteImageKey = regexp.MustCompile(`^quote/\d{4}/\d{2}/[0-9a-f]{32}\.(jpg|jpeg|png|webp)$`)
)

// IsQuoteModelKey and IsQuoteImageKey exist so a customer cannot post a key
// they did not get from us. Without this, "fileKey" is free text that the
// admin screen later turns into a signed read, and a hostile value such as
// "product/..." or another customer's key would be read with our credentials.
func IsQuoteModelKey(k string) bool { return quoteModelKey.MatchString(k) }
func IsQuoteImageKey(k string) bool { return quoteImageKey.MatchString(k) }
