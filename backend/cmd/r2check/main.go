// Command r2check proves the R2 settings in backend/.env work, end to end,
// without starting the API or touching the database.
//
//	go run ./cmd/r2check
//
// It signs an upload, PUTs a few bytes to the public bucket, reads them back
// through the public URL (the address a browser will use), then deletes the
// object. With R2_PRIVATE_BUCKET set it does the same for the private bucket
// and confirms the public URL cannot read it. Nothing it prints is secret.
package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/Ash-0002/utsushi/backend/internal/storage"
)

func main() {
	_ = godotenv.Load()
	get := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	s := storage.New(storage.Config{
		AccountID: get("R2_ACCOUNT_ID"), AccessKeyID: get("R2_ACCESS_KEY_ID"),
		SecretAccessKey: get("R2_SECRET_ACCESS_KEY"), Bucket: get("R2_BUCKET"),
		PrivateBucket: get("R2_PRIVATE_BUCKET"), PublicBaseURL: get("R2_PUBLIC_BASE_URL"),
		Endpoint: get("R2_ENDPOINT"),
	})
	if !s.Enabled() {
		fail("R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY or R2_BUCKET is empty in backend/.env")
	}
	for _, w := range s.Warnings() {
		fmt.Println("WARN ", w)
	}

	ok := true
	ok = check(s, "public bucket", "product", false) && ok
	if get("R2_PRIVATE_BUCKET") != "" && get("R2_PRIVATE_BUCKET") != get("R2_BUCKET") {
		ok = check(s, "private bucket", "quote", true) && ok
	} else {
		fmt.Println("SKIP  private bucket: R2_PRIVATE_BUCKET not set")
	}
	if !ok {
		os.Exit(1)
	}
	fmt.Println("\nAll checks passed. Uploads will work from the API.")
}

func check(s *storage.Signer, label, prefix string, private bool) bool {
	key, _ := storage.NewKey("_check/"+prefix, "txt", time.Now())
	body := []byte("utsushi r2check " + time.Now().Format(time.RFC3339))

	put, err := s.PresignPut(key, "text/plain", int64(len(body)), private, 5*time.Minute)
	if err != nil {
		return bad(label, "sign", err)
	}
	req, _ := http.NewRequest(http.MethodPut, put.URL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	if st, msg := do(req); st != 200 {
		return bad(label, "PUT upload", fmt.Errorf("HTTP %d %s%s", st, msg, hint(st)))
	}
	fmt.Printf("OK    %s: upload accepted\n", label)

	if private {
		getURL, _ := s.PresignGet(key, 5*time.Minute)
		req, _ = http.NewRequest(http.MethodGet, getURL, nil)
		if st, _ := do(req); st != 200 {
			return bad(label, "signed read", fmt.Errorf("HTTP %d", st))
		}
		fmt.Printf("OK    %s: signed 15-minute read works\n", label)
		if s.HasPublicURL() {
			req, _ = http.NewRequest(http.MethodGet, s.PublicURL(key), nil)
			if st, _ := do(req); st == 200 {
				fmt.Printf("FAIL  %s: the object is readable from the PUBLIC url. Turn public access off for this bucket.\n", label)
				cleanup(s, key, private)
				return false
			}
			fmt.Printf("OK    %s: not readable from the public url (good)\n", label)
		}
	} else if s.HasPublicURL() {
		req, _ = http.NewRequest(http.MethodGet, s.PublicURL(key), nil)
		st, msg := do(req)
		if st != 200 {
			cleanup(s, key, private)
			return bad(label, "public read", fmt.Errorf("HTTP %d %s. Is public access on for the bucket, and is R2_PUBLIC_BASE_URL its r2.dev or custom-domain address?", st, msg))
		}
		fmt.Printf("OK    %s: readable at the public url\n", label)
	}
	if st := cleanup(s, key, private); st/100 == 2 {
		fmt.Printf("OK    %s: test object deleted\n", label)
	} else {
		fmt.Printf("WARN  %s: could not delete the test object (HTTP %d). Remove %s by hand; the token may lack delete rights.\n", label, st, key)
	}
	return true
}

func cleanup(s *storage.Signer, key string, private bool) int {
	u, _ := s.PresignDelete(key, private, 5*time.Minute)
	req, _ := http.NewRequest(http.MethodDelete, u, nil)
	st, _ := do(req)
	return st
}

func do(req *http.Request) (int, string) {
	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	return resp.StatusCode, strings.TrimSpace(string(b))
}

func hint(status int) string {
	switch status {
	case 403:
		return " -- the keys are wrong, or the API token does not cover this bucket (give it Object Read & Write)"
	case 404:
		return " -- the bucket name is wrong"
	}
	return ""
}

func bad(label, step string, err error) bool {
	fmt.Printf("FAIL  %s: %s: %v\n", label, step, err)
	return false
}

func fail(msg string) {
	fmt.Println("FAIL ", msg)
	os.Exit(1)
}
