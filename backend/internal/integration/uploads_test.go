package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

const validModelKey = "quote/2026/12/0123456789abcdef0123456789abcdef.stl"
const validPhotoKey = "quote/2026/12/fedcba9876543210fedcba9876543210.jpg"

type signedUpload struct {
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	Key       string            `json:"key"`
	PublicURL string            `json:"publicUrl"`
	ExpiresIn int               `json:"expiresInSeconds"`
}

func signBody(name, ctype string, size int) map[string]any {
	return map[string]any{"filename": name, "contentType": ctype, "sizeBytes": size}
}

// A customer with no account can sign an upload for a model, and what comes
// back must point at the private bucket and carry no public address.
func TestPublicSignGivesAPrivateUpload(t *testing.T) {
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})

	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/uploads/sign",
		Body: signBody("knob.stl", "", 2_000_000)})
	res.ExpectStatus(t, http.StatusOK)

	var out signedUpload
	res.DecodeData(t, &out)
	u, err := url.Parse(out.UploadURL)
	if err != nil {
		t.Fatal(err)
	}
	if out.Method != "PUT" || !strings.HasPrefix(out.Key, "quote/") || out.PublicURL != "" {
		t.Errorf("unexpected: %+v", out)
	}
	if !strings.HasPrefix(u.Path, "/test-private/quote/") {
		t.Errorf("customer file would go to %s", u.Path)
	}
	if out.ExpiresIn != 600 || out.Headers["Content-Type"] != "application/octet-stream" {
		t.Errorf("unexpected: %+v", out)
	}
	if strings.Contains(string(res.Raw), "test-secret-not-real") {
		t.Fatal("the secret key appeared in a response")
	}
}

func TestPublicSignRefusesWhatItShould(t *testing.T) {
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})
	for name, body := range map[string]map[string]any{
		"script":    signBody("run.sh", "", 10),
		"too big":   signBody("big.stl", "", 51<<20),
		"empty":     signBody("a.stl", "", 0),
		"wrong typ": signBody("a.png", "image/webp", 10),
	} {
		res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/uploads/sign", Body: body})
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d %s", name, res.Status, res.Raw)
		}
	}
}

func TestSignAnswers503WhenStorageIsOff(t *testing.T) {
	env := testsupport.NewEnv(t) // no R2 values
	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/uploads/sign",
		Body: signBody("a.stl", "", 10)})
	res.ExpectStatus(t, http.StatusServiceUnavailable)
	res.ExpectCode(t, "SERVICE_UNAVAILABLE")

	admin := env.LoginAdmin(t, "owner@example.com")
	res = env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/uploads/sign", signBody("a.png", "", 10)))
	res.ExpectStatus(t, http.StatusServiceUnavailable)
}

// Only a signed-in owner may write to the public bucket.
func TestProductImageSigningNeedsAnAdmin(t *testing.T) {
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})

	anon := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/admin/uploads/sign",
		Body: signBody("a.webp", "image/webp", 10)})
	anon.ExpectStatus(t, http.StatusUnauthorized)

	// And the public route will not sign into the product area, whatever it is asked.
	pub := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/uploads/sign",
		Body: map[string]any{"filename": "a.webp", "contentType": "image/webp", "sizeBytes": 10, "purpose": "product_image"}})
	pub.ExpectStatus(t, http.StatusOK)
	var out signedUpload
	pub.DecodeData(t, &out)
	if !strings.HasPrefix(out.Key, "quote/") || out.PublicURL != "" {
		t.Fatalf("public caller got a product key: %+v", out)
	}

	admin := env.LoginAdmin(t, "owner@example.com")
	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/uploads/sign", signBody("Poster.webp", "image/webp", 90_000)))
	res.ExpectStatus(t, http.StatusOK)
	var img signedUpload
	res.DecodeData(t, &img)
	if !strings.HasPrefix(img.Key, "product/") || img.PublicURL != "https://media.example.test/"+img.Key {
		t.Errorf("unexpected: %+v", img)
	}
	if u, _ := url.Parse(img.UploadURL); !strings.HasPrefix(u.Path, "/test-media/product/") {
		t.Errorf("product image would go to %s", u.Path)
	}
}

// The whole customer path: sign, post the quote with the keys, and see the
// admin get working read links while the list shows none.
func TestQuoteKeysRoundTripToTheAdmin(t *testing.T) {
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})

	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: map[string]any{
		"name": "Custom Caller", "phone": "9876543210",
		"fileKey": validModelKey, "fileName": "knob.stl", "fileSizeBytes": 2_000_000,
		"referenceKeys": []string{validPhotoKey},
	}})
	res.ExpectStatus(t, http.StatusCreated)

	admin := env.LoginAdmin(t, "owner@example.com")

	list := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes", nil))
	list.ExpectStatus(t, http.StatusOK)
	if strings.Contains(string(list.Raw), "quote/2026") {
		t.Errorf("the list leaked a storage key: %s", list.Raw)
	}

	var id string
	if err := env.DB.Pool.QueryRow(context.Background(), `SELECT id FROM quote_requests`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	one := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes/"+id, nil))
	one.ExpectStatus(t, http.StatusOK)

	var q struct {
		FileURL            string   `json:"fileUrl"`
		ReferenceImageURLs []string `json:"referenceImageUrls"`
	}
	one.DecodeData(t, &q)
	for _, link := range append([]string{q.FileURL}, q.ReferenceImageURLs...) {
		if !strings.Contains(link, "/test-private/quote/") || !strings.Contains(link, "X-Amz-Expires=900") ||
			!strings.Contains(link, "X-Amz-Signature=") {
			t.Errorf("not a 15-minute private read link: %s", link)
		}
	}
	if len(q.ReferenceImageURLs) != 1 {
		t.Errorf("photos = %v", q.ReferenceImageURLs)
	}
}

// Without this check fileKey is free text that the admin screen later signs a
// read for with our credentials.
func TestQuoteRefusesKeysWeDidNotIssue(t *testing.T) {
	bad := []map[string]any{
		{"fileKey": "uploads/model.stl"},
		{"fileKey": "product/2026/12/0123456789abcdef0123456789abcdef.webp"},
		{"fileKey": "quote/../../secret"},
		{"fileKey": validModelKey, "referenceKeys": []string{validModelKey}},
		{"fileKey": validModelKey, "referenceKeys": []string{validPhotoKey, validPhotoKey, validPhotoKey, validPhotoKey, validPhotoKey}},
	}
	for i, extra := range bad {
		env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})
		body := map[string]any{"name": "Custom Caller", "phone": "9876543210", "description": "x"}
		for k, v := range extra {
			body[k] = v
		}
		raw, _ := json.Marshal(extra)
		res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: body})
		if res.Status != http.StatusUnprocessableEntity {
			t.Errorf("case %d %s: status %d", i, raw, res.Status)
		}
		if n := env.CountRows(t, "quote_requests", ""); n != 0 {
			t.Errorf("case %d stored a quote", i)
		}
	}
}

// Instagram covers go under social/, only when an admin asks, and the public
// route cannot be talked into writing there. An unknown purpose is not a way to
// choose any other prefix.
func TestSocialCoverPrefixIsAdminOnly(t *testing.T) {
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{Config: testsupport.WithTestStorage})
	admin := env.LoginAdmin(t, "owner@example.com")

	body := signBody("cover.webp", "image/webp", 90_000)
	body["purpose"] = "social"
	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/uploads/sign", body))
	res.ExpectStatus(t, http.StatusOK)
	var out signedUpload
	res.DecodeData(t, &out)
	if !strings.HasPrefix(out.Key, "social/") || out.PublicURL == "" {
		t.Errorf("social cover: %+v", out)
	}

	body["purpose"] = "../../quote"
	res = env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/uploads/sign", body))
	res.ExpectStatus(t, http.StatusOK)
	res.DecodeData(t, &out)
	if !strings.HasPrefix(out.Key, "product/") {
		t.Errorf("an unknown purpose chose its own prefix: %s", out.Key)
	}

	// The public route ignores purpose entirely.
	pub := signBody("knob.stl", "", 1_000_000)
	pub["purpose"] = "social"
	res = env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/uploads/sign", Body: pub})
	res.ExpectStatus(t, http.StatusOK)
	res.DecodeData(t, &out)
	if !strings.HasPrefix(out.Key, "quote/") {
		t.Errorf("public sign honoured purpose: %s", out.Key)
	}
}
