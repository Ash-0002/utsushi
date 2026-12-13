package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/storage"
)

func testUploads(enabled bool) *UploadService {
	c := storage.Config{PublicBaseURL: "https://media.example.test", Now: func() time.Time {
		return time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	}}
	if enabled {
		c.AccountID, c.AccessKeyID, c.SecretAccessKey = "acct", "KEY", "secret"
		c.Bucket, c.PrivateBucket = "media", "private"
	}
	s := NewUploadService(storage.New(c))
	s.now = func() time.Time { return time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) }
	return s
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var fe *FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("want a field error, got %v", err)
	}
	return fe.Fields
}

func TestProductImageRules(t *testing.T) {
	s := testUploads(true)

	ok, err := s.SignProductImage(SignRequest{Filename: "Suzuka Poster.WEBP", ContentType: "image/webp", SizeBytes: 90_000})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ok.Key, "product/2026/12/") || !strings.HasSuffix(ok.Key, ".webp") {
		t.Errorf("key = %s", ok.Key)
	}
	if ok.PublicURL != "https://media.example.test/"+ok.Key {
		t.Errorf("public url = %s", ok.PublicURL)
	}
	if !strings.Contains(ok.UploadURL, "/media/product/") {
		t.Errorf("went to the wrong bucket: %s", ok.UploadURL)
	}

	cases := []struct {
		name  string
		req   SignRequest
		field string
	}{
		{"stl is not an image", SignRequest{Filename: "a.stl", SizeBytes: 5}, "filename"},
		{"exe", SignRequest{Filename: "a.exe", SizeBytes: 5}, "filename"},
		{"type disagrees", SignRequest{Filename: "a.png", ContentType: "image/webp", SizeBytes: 5}, "contentType"},
		{"too big", SignRequest{Filename: "a.png", SizeBytes: 9 << 20}, "sizeBytes"},
		{"empty", SignRequest{Filename: "a.png", SizeBytes: 0}, "sizeBytes"},
		{"no name", SignRequest{SizeBytes: 5}, "filename"},
		{"no extension", SignRequest{Filename: "poster", SizeBytes: 5}, "filename"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.SignProductImage(tc.req)
			if fieldsOf(t, err)[tc.field] == "" {
				t.Errorf("no %s error: %v", tc.field, err)
			}
		})
	}
}

func TestQuoteFileRules(t *testing.T) {
	s := testUploads(true)

	m, err := s.SignQuoteFile(SignRequest{Filename: "knob.STL", ContentType: "application/vnd.ms-pki.stl", SizeBytes: 40 << 20})
	if err != nil {
		t.Fatalf("a real STL from a browser was refused: %v", err)
	}
	if m.PublicURL != "" {
		t.Error("a customer file was given a public URL")
	}
	if !storage.IsQuoteModelKey(m.Key) || !strings.Contains(m.UploadURL, "/private/quote/") {
		t.Errorf("key %s url %s", m.Key, m.UploadURL)
	}
	if m.Headers["Content-Type"] != "application/octet-stream" {
		t.Errorf("headers = %v", m.Headers)
	}

	p, err := s.SignQuoteFile(SignRequest{Filename: "photo.jpeg", ContentType: "image/jpg", SizeBytes: 3 << 20})
	if err != nil || !storage.IsQuoteImageKey(p.Key) || p.Headers["Content-Type"] != "image/jpeg" {
		t.Fatalf("photo: %+v %v", p, err)
	}

	if _, err := s.SignQuoteFile(SignRequest{Filename: "k.stl", SizeBytes: 51 << 20}); fieldsOf(t, err)["sizeBytes"] == "" {
		t.Error("51 MB model accepted")
	}
	if _, err := s.SignQuoteFile(SignRequest{Filename: "p.png", SizeBytes: 9 << 20}); fieldsOf(t, err)["sizeBytes"] == "" {
		t.Error("9 MB photo accepted")
	}
	if _, err := s.SignQuoteFile(SignRequest{Filename: "run.sh", SizeBytes: 10}); fieldsOf(t, err)["filename"] == "" {
		t.Error(".sh accepted")
	}
}

func TestDisabledStorageIsUnavailableNotAnError(t *testing.T) {
	s := testUploads(false)
	if _, err := s.SignQuoteFile(SignRequest{Filename: "a.stl", SizeBytes: 5}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("quote: %v", err)
	}
	if _, err := s.SignProductImage(SignRequest{Filename: "a.png", SizeBytes: 5}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("product: %v", err)
	}
}

// ReadURL is the one place a stored string becomes a signed read, so it must
// refuse anything that is not a key we issued.
func TestReadURLRefusesForeignKeys(t *testing.T) {
	s := testUploads(true)
	for _, k := range []string{"", "product/2026/12/" + strings.Repeat("a", 32) + ".webp", "../etc/passwd", "uploads/model.stl"} {
		if _, err := s.ReadURL(k); !errors.Is(err, ErrNotFound) {
			t.Errorf("signed a read for %q: %v", k, err)
		}
	}
	good := "quote/2026/12/" + strings.Repeat("c", 32) + ".stl"
	u, err := s.ReadURL(good)
	if err != nil || !strings.Contains(u, "X-Amz-Expires=900") {
		t.Errorf("good key: %s %v", u, err)
	}
}
