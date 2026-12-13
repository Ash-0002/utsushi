// Package storage signs requests to Cloudflare R2 so the browser can talk to
// the bucket directly.
//
// R2 speaks the S3 protocol, and a presigned URL is just a normal S3 request
// with its signature moved into the query string. Rather than pull in the AWS
// SDK (tens of megabytes of dependency for one function), this file does the
// signing itself with the standard library. The algorithm is AWS Signature
// Version 4, and presign_test.go checks it against the worked example Amazon
// publishes, so a typo here fails a test instead of failing in production.
//
// Nothing in this package makes a network call. It only builds URLs.
package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Config is everything the signer needs. Bucket holds product images and is
// served publicly. PrivateBucket holds customer files and must never be made
// public; when it is empty customer files share Bucket (see Warnings).
type Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PrivateBucket   string
	PublicBaseURL   string

	// Endpoint overrides where requests go, as scheme://host[:port]. Leave it
	// empty for Cloudflare. It exists so the API can be run against a local
	// stand-in (or MinIO) when developing without internet.
	Endpoint string
	// Now is replaceable so tests can pin the clock.
	Now func() time.Time
}

// Signer builds presigned URLs. The zero value is not usable; call New.
type Signer struct {
	c Config
}

func New(c Config) *Signer {
	if c.Now == nil {
		c.Now = time.Now
	}
	c.PublicBaseURL = strings.TrimRight(c.PublicBaseURL, "/")
	return &Signer{c: c}
}

// Enabled reports whether every value needed to sign is present. The public
// base URL is not required to sign, only to show a product image afterwards,
// so it is checked separately by PublicURL's caller.
func (s *Signer) Enabled() bool {
	return s != nil &&
		s.c.AccountID != "" && s.c.AccessKeyID != "" &&
		s.c.SecretAccessKey != "" && s.c.Bucket != ""
}

// HasPublicURL reports whether PublicURL will return something usable.
func (s *Signer) HasPublicURL() bool {
	return s != nil && s.c.PublicBaseURL != ""
}

// Warnings lists configuration mistakes worth a log line at boot. They are
// warnings and not errors because the site still works; it is the images or
// the privacy promise that quietly will not.
func (s *Signer) Warnings() []string {
	var out []string
	if s == nil || !s.Enabled() {
		return out
	}
	if s.c.PublicBaseURL == "" {
		out = append(out, "R2_PUBLIC_BASE_URL is empty: uploads work but product images cannot be shown")
	}
	if strings.Contains(s.c.PublicBaseURL, "r2.cloudflarestorage.com") {
		out = append(out, "R2_PUBLIC_BASE_URL is the private S3 API address; use the bucket's r2.dev public URL or a custom domain")
	}
	if s.c.PrivateBucket == "" || s.c.PrivateBucket == s.c.Bucket {
		out = append(out, "R2_PRIVATE_BUCKET is not set: customer files are stored in the public bucket and are readable by anyone who has the link")
	}
	return out
}

// PublicURL is where a product image can be fetched by anyone.
func (s *Signer) PublicURL(key string) string {
	return s.c.PublicBaseURL + "/" + escapePath(key)
}

// PutRequest is what the browser must do with an upload: PUT the bytes to URL
// carrying exactly these headers. Content-Length is signed too, which is what
// makes the size cap real: an upload of a different size gets a 403 from R2
// instead of being stored.
type PutRequest struct {
	URL     string            `json:"uploadUrl"`
	Headers map[string]string `json:"headers"`
}

// PresignPut signs an upload of exactly size bytes of contentType to key.
// Private picks the customer bucket.
func (s *Signer) PresignPut(key, contentType string, size int64, private bool, ttl time.Duration) (*PutRequest, error) {
	if !s.Enabled() {
		return nil, errors.New("storage is not configured")
	}
	if size <= 0 {
		return nil, errors.New("size must be positive")
	}
	headers := map[string]string{
		"content-type":   contentType,
		"content-length": strconv.FormatInt(size, 10),
	}
	u := s.presign("PUT", s.bucket(private), key, headers, ttl)
	return &PutRequest{
		URL: u,
		Headers: map[string]string{
			"Content-Type": contentType,
			// The browser sets Content-Length itself and forbids scripts
			// from setting it; it is listed so the contract is visible.
		},
	}, nil
}

// PresignGet signs a read of a private object, valid for ttl.
func (s *Signer) PresignGet(key string, ttl time.Duration) (string, error) {
	if !s.Enabled() {
		return "", errors.New("storage is not configured")
	}
	return s.presign("GET", s.bucket(true), key, nil, ttl), nil
}

// PresignDelete signs a delete of key. Used by the r2check command to clean
// up after itself.
func (s *Signer) PresignDelete(key string, private bool, ttl time.Duration) (string, error) {
	if !s.Enabled() {
		return "", errors.New("storage is not configured")
	}
	return s.presign("DELETE", s.bucket(private), key, nil, ttl), nil
}

func (s *Signer) bucket(private bool) string {
	if private && s.c.PrivateBucket != "" {
		return s.c.PrivateBucket
	}
	return s.c.Bucket
}

// target returns the scheme and host requests are sent to.
func (s *Signer) target() (scheme, host string) {
	if e := s.c.Endpoint; e != "" {
		if i := strings.Index(e, "://"); i > 0 {
			return e[:i], strings.TrimRight(e[i+3:], "/")
		}
	}
	return "https", s.c.AccountID + ".r2.cloudflarestorage.com"
}

func (s *Signer) presign(method, bucket, key string, extra map[string]string, ttl time.Duration) string {
	scheme, host := s.target()
	path := "/" + bucket + "/" + key
	q := sign(signInput{
		method:  method,
		host:    host,
		path:    path,
		headers: extra,
		access:  s.c.AccessKeyID,
		secret:  s.c.SecretAccessKey,
		region:  "auto",
		now:     s.c.Now().UTC(),
		ttl:     ttl,
	})
	return scheme + "://" + host + escapePath(path) + "?" + q
}

type signInput struct {
	method  string
	host    string
	path    string // unescaped, leading slash
	headers map[string]string
	access  string
	secret  string
	region  string
	now     time.Time
	ttl     time.Duration
}

// sign returns the full query string, signature included.
func sign(in signInput) string {
	amzDate := in.now.Format("20060102T150405Z")
	day := in.now.Format("20060102")
	scope := day + "/" + in.region + "/s3/aws4_request"

	// Signed headers: host always, plus whatever the caller pinned. Names are
	// lowercase and sorted; values are trimmed.
	hdr := map[string]string{"host": in.host}
	for k, v := range in.headers {
		hdr[strings.ToLower(k)] = strings.TrimSpace(v)
	}
	names := make([]string, 0, len(hdr))
	for k := range hdr {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, k := range names {
		canonHeaders.WriteString(k + ":" + hdr[k] + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	query := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    in.access + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.FormatInt(int64(in.ttl/time.Second), 10),
		"X-Amz-SignedHeaders": signedHeaders,
	}
	canonQuery := encodeQuery(query)

	canonical := strings.Join([]string{
		in.method,
		escapePath(in.path),
		canonQuery,
		canonHeaders.String(),
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	hash := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(hash[:]),
	}, "\n")

	k := hmacSHA256([]byte("AWS4"+in.secret), day)
	k = hmacSHA256(k, in.region)
	k = hmacSHA256(k, "s3")
	k = hmacSHA256(k, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(k, toSign))

	return canonQuery + "&X-Amz-Signature=" + signature
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

func encodeQuery(q map[string]string) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, uriEncode(k)+"="+uriEncode(q[k]))
	}
	return strings.Join(parts, "&")
}

// uriEncode percent-encodes everything except the RFC 3986 unreserved set,
// which is what SigV4 requires (and url.QueryEscape does not do: it turns a
// space into "+", and leaves "~" ambiguous across versions).
func uriEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// escapePath encodes each path segment and keeps the slashes. S3 signs the
// path encoded exactly once.
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = uriEncode(s)
	}
	return strings.Join(segs, "/")
}
