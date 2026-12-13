package storage

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestSignMatchesAmazonsWorkedExample is the one test that matters here. The
// values are from "Authenticating requests: using query parameters" in the S3
// documentation. If the canonical request, the signing-key chain or the
// encoding is wrong by one byte, the signature below changes.
func TestSignMatchesAmazonsWorkedExample(t *testing.T) {
	got := sign(signInput{
		method: "GET",
		host:   "examplebucket.s3.amazonaws.com",
		path:   "/test.txt",
		access: "AKIAIOSFODNN7EXAMPLE",
		secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		region: "us-east-1",
		now:    time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC),
		ttl:    86400 * time.Second,
	})
	const want = "aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if !strings.HasSuffix(got, "X-Amz-Signature="+want) {
		t.Fatalf("signature mismatch:\n got %s\nwant ...%s", got, want)
	}
}

func testSigner() *Signer {
	return New(Config{
		AccountID: "acct", AccessKeyID: "AKID", SecretAccessKey: "secret",
		Bucket: "media", PrivateBucket: "private", PublicBaseURL: "https://pub-x.r2.dev/",
		Now: func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) },
	})
}

func TestPresignPutPinsTypeAndSize(t *testing.T) {
	req, err := testSigner().PresignPut("product/2026/12/ab.webp", "image/webp", 1234, false, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "acct.r2.cloudflarestorage.com" || u.Path != "/media/product/2026/12/ab.webp" {
		t.Fatalf("bad target: %s", req.URL)
	}
	q := u.Query()
	if q.Get("X-Amz-SignedHeaders") != "content-length;content-type;host" {
		t.Fatalf("signed headers = %q", q.Get("X-Amz-SignedHeaders"))
	}
	if q.Get("X-Amz-Expires") != "600" || q.Get("X-Amz-Date") != "20261212T100000Z" {
		t.Fatalf("expiry/date wrong: %v", q)
	}
	if req.Headers["Content-Type"] != "image/webp" {
		t.Fatalf("headers = %v", req.Headers)
	}
}

// A different size or type must produce a different signature, or the cap is
// decoration.
func TestSignatureChangesWithSizeAndType(t *testing.T) {
	s := testSigner()
	sig := func(ct string, n int64) string {
		r, _ := s.PresignPut("k.webp", ct, n, false, time.Minute)
		u, _ := url.Parse(r.URL)
		return u.Query().Get("X-Amz-Signature")
	}
	base := sig("image/webp", 100)
	if base == sig("image/webp", 101) {
		t.Error("size is not part of the signature")
	}
	if base == sig("image/png", 100) {
		t.Error("content type is not part of the signature")
	}
}

func TestPrivateBucketIsUsedForCustomerFiles(t *testing.T) {
	s := testSigner()
	put, _ := s.PresignPut("quote/2026/12/x.stl", "application/octet-stream", 5, true, time.Minute)
	if !strings.Contains(put.URL, "/private/quote/") {
		t.Errorf("put went to %s", put.URL)
	}
	get, _ := s.PresignGet("quote/2026/12/x.stl", 15*time.Minute)
	if !strings.Contains(get, "/private/quote/") || !strings.Contains(get, "X-Amz-Expires=900") {
		t.Errorf("get = %s", get)
	}
}

func TestPublicURLAndWarnings(t *testing.T) {
	s := testSigner()
	if got := s.PublicURL("product/a b.webp"); got != "https://pub-x.r2.dev/product/a%20b.webp" {
		t.Errorf("PublicURL = %s", got)
	}
	if len(s.Warnings()) != 0 {
		t.Errorf("clean config warned: %v", s.Warnings())
	}
	bad := New(Config{AccountID: "a", AccessKeyID: "k", SecretAccessKey: "s", Bucket: "b",
		PublicBaseURL: "https://a.r2.cloudflarestorage.com"})
	if len(bad.Warnings()) != 2 {
		t.Errorf("want 2 warnings (api address, shared bucket), got %v", bad.Warnings())
	}
}

func TestDisabledWithoutSecret(t *testing.T) {
	s := New(Config{AccountID: "a", AccessKeyID: "k", Bucket: "b"})
	if s.Enabled() {
		t.Fatal("enabled without a secret key")
	}
	if _, err := s.PresignPut("k", "image/webp", 1, false, time.Minute); err == nil {
		t.Fatal("signed while disabled")
	}
}

func TestKeys(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	k, err := NewKey("quote", "stl", now)
	if err != nil || !IsQuoteModelKey(k) || IsQuoteImageKey(k) {
		t.Fatalf("key %q err %v", k, err)
	}
	for _, bad := range []string{"", "product/2026/12/" + strings.Repeat("a", 32) + ".stl",
		"quote/2026/12/../../x.stl", "quote/2026/12/" + strings.Repeat("A", 32) + ".stl",
		"quote/2026/12/" + strings.Repeat("a", 32) + ".exe"} {
		if IsQuoteModelKey(bad) || IsQuoteImageKey(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}
