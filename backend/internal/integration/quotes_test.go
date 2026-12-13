package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// POST /api/v1/quotes allows three calls per hour per IP, and the limiter
// lives as long as the engine. Tests below therefore build their own env and
// never spend more than three public submissions in one.

type adminQuote struct {
	ID                 string   `json:"id"`
	Reference          string   `json:"reference"`
	Name               string   `json:"name"`
	Phone              string   `json:"phone"`
	Email              *string  `json:"email"`
	Description        string   `json:"description"`
	Material           string   `json:"material"`
	Finish             string   `json:"finish"`
	Quantity           int      `json:"quantity"`
	NeededBy           *string  `json:"neededBy"`
	ReferenceImageURLs []string `json:"referenceImageUrls"`
	Status             string   `json:"status"`
	QuotedPricePaise   *int     `json:"quotedPricePaise"`
	AdminNote          *string  `json:"adminNote"`
}

// TestQuoteCreateReturnsOnlyAReference: the public response carries the
// reference and nothing else, because nothing else on the record is a public
// caller's business.
func TestQuoteCreateReturnsOnlyAReference(t *testing.T) {
	env := testsupport.NewEnv(t)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/quotes",
		Body: map[string]any{
			"name":        "Custom Caller",
			"phone":       "+91 98765 43210",
			"email":       "caller@example.com",
			"description": "A bracket for a shelf, 4 mm thick.",
			"material":    "PETG",
			"finish":      "fine",
			"quantity":    3,
			"neededBy":    "2027-01-15",
			"colourName":  "Bone",
		},
	})
	res.ExpectStatus(t, http.StatusCreated)

	var body map[string]json.RawMessage
	res.DecodeData(t, &body)
	if len(body) != 1 {
		t.Errorf("the public quote response carries %d keys, want only a reference: %s",
			len(body), res.Raw)
	}
	var reference string
	if err := json.Unmarshal(body["reference"], &reference); err != nil {
		t.Fatalf("decode reference: %v", err)
	}
	// The sequence starts at 1 and the reference is zero-padded to four.
	if reference != "Q-0001" {
		t.Errorf("reference = %q, want %q", reference, "Q-0001")
	}

	// The phone was normalised on the way in, which is what makes the stored
	// value comparable to a later search.
	var phone, material, finish string
	var quantity int
	var neededBy *string
	var imageURLs []string
	err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT phone, material, finish, quantity, needed_by::TEXT, reference_image_urls
		  FROM quote_requests WHERE reference = $1`, reference).
		Scan(&phone, &material, &finish, &quantity, &neededBy, &imageURLs)
	if err != nil {
		t.Fatalf("read quote: %v", err)
	}
	if phone != "9876543210" {
		t.Errorf("stored phone = %q, want the normalised %q", phone, "9876543210")
	}
	if material != "PETG" || finish != "fine" || quantity != 3 {
		t.Errorf("stored (material, finish, quantity) = (%q, %q, %d), want (PETG, fine, 3)",
			material, finish, quantity)
	}
	if neededBy == nil || *neededBy != "2027-01-15" {
		t.Errorf("stored needed_by = %v, want 2027-01-15", neededBy)
	}
	// A TEXT[] column with a '{}' default must scan as an empty slice, not a
	// nil that would render as JSON null.
	if imageURLs == nil {
		t.Error("reference_image_urls scanned as nil, want an empty slice")
	}
}

// TestQuoteNeedsADescriptionOrAFile mirrors quotes_body_check: "can you print
// this?" with neither is not a request anyone can quote. The constraint and
// the service agree, and the caller must get the service's sentence.
func TestQuoteNeedsADescriptionOrAFile(t *testing.T) {
	env := testsupport.NewEnv(t)

	empty := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/quotes",
		Body: map[string]any{
			"name": "Custom Caller", "phone": "9876543210",
		},
	})
	empty.ExpectStatus(t, http.StatusUnprocessableEntity)
	empty.ExpectCode(t, "VALIDATION_FAILED")
	if empty.Error.Fields["description"] == "" {
		t.Errorf("no description field error: %s", empty.Raw)
	}

	// A file key alone is enough.
	withFile := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/quotes",
		Body: map[string]any{
			"name": "Custom Caller", "phone": "9876543210",
			"fileKey": "quote/2026/12/0123456789abcdef0123456789abcdef.stl", "fileName": "model.stl",
			"fileSizeBytes": 1048576,
		},
	})
	withFile.ExpectStatus(t, http.StatusCreated)

	if n := env.CountRows(t, "quote_requests", ""); n != 1 {
		t.Errorf("quote_requests = %d, want 1", n)
	}
}

// TestQuoteRejectsBadVocabulary keeps the CHECK constraints in migration 0005
// from being the thing that answers the customer.
func TestQuoteRejectsBadVocabulary(t *testing.T) {
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"unknown material", map[string]any{"material": "ABS"}, "material"},
		{"unknown finish", map[string]any{"finish": "mirror"}, "finish"},
		{"absurd quantity", map[string]any{"quantity": 100000}, "quantity"},
	}

	// One env per case: POST /quotes allows three calls per hour per IP and
	// the limiter lives as long as the engine, so a shared engine would put
	// this table right on the limit.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := testsupport.NewEnv(t)
			body := map[string]any{
				"name": "Custom Caller", "phone": "9876543210",
				"description": "A bracket",
			}
			for k, v := range tc.body {
				body[k] = v
			}
			res := env.Do(t, testsupport.Request{
				Method: http.MethodPost, Path: "/api/v1/quotes", Body: body})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			if res.Error.Fields[tc.field] == "" {
				t.Errorf("no %s field error: %s", tc.field, res.Raw)
			}
			if n := env.CountRows(t, "quote_requests", ""); n != 0 {
				t.Errorf("quote_requests = %d, want 0", n)
			}
		})
	}
}

// TestQuoteDefaultsAreApplied: a bare request gets material "unsure", finish
// "standard", quantity 1 and status "new", so the admin queue is never shown
// a half-formed row.
func TestQuoteDefaultsAreApplied(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/quotes",
		Body: map[string]any{
			"name": "Minimal Caller", "phone": "9876543210",
			"description": "Something like a doorstop",
		},
	})
	res.ExpectStatus(t, http.StatusCreated)

	list := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes", nil))
	list.ExpectStatus(t, http.StatusOK)
	var quotes []adminQuote
	list.DecodeData(t, &quotes)
	if len(quotes) != 1 {
		t.Fatalf("quotes = %d, want 1", len(quotes))
	}
	q := quotes[0]
	if q.Material != "unsure" || q.Finish != "standard" || q.Quantity != 1 || q.Status != "new" {
		t.Errorf("defaults = (%q, %q, %d, %q), want (unsure, standard, 1, new)",
			q.Material, q.Finish, q.Quantity, q.Status)
	}
	if q.ReferenceImageURLs == nil {
		t.Error("referenceImageUrls is null, want an empty array")
	}
	if q.NeededBy != nil {
		t.Errorf("neededBy = %v, want null", *q.NeededBy)
	}
}

// TestQuoteAdminUpdate covers the CASE WHEN pairs in the UPDATE: a nil field
// is "leave alone", a supplied one is written, and the RETURNING clause hands
// back the row in one round trip.
func TestQuoteAdminUpdate(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	var id string
	err := env.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO quote_requests (name, phone, description)
		VALUES ('Quoter','9876543210','A bracket') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("insert quote: %v", err)
	}

	// Price and note only: the status must stay "new".
	priced := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/quotes/"+id,
		map[string]any{"quotedPricePaise": 125000, "adminNote": "Two hours of print time"}))
	priced.ExpectStatus(t, http.StatusOK)
	var afterPrice adminQuote
	priced.DecodeData(t, &afterPrice)
	if afterPrice.QuotedPricePaise == nil || *afterPrice.QuotedPricePaise != 125000 {
		t.Errorf("quotedPricePaise = %v, want 125000", afterPrice.QuotedPricePaise)
	}
	if afterPrice.Status != "new" {
		t.Errorf("status = %q, want it untouched at %q", afterPrice.Status, "new")
	}

	// Status only: the price and note must survive.
	moved := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/quotes/"+id,
		map[string]any{"status": "quoted"}))
	moved.ExpectStatus(t, http.StatusOK)
	var afterStatus adminQuote
	moved.DecodeData(t, &afterStatus)
	if afterStatus.Status != "quoted" {
		t.Errorf("status = %q, want %q", afterStatus.Status, "quoted")
	}
	if afterStatus.QuotedPricePaise == nil || *afterStatus.QuotedPricePaise != 125000 {
		t.Errorf("quotedPricePaise = %v after a status-only patch, want it kept",
			afterStatus.QuotedPricePaise)
	}
	if afterStatus.AdminNote == nil {
		t.Error("adminNote was cleared by a status-only patch")
	}
}

// TestQuoteAdminUpdateRejectsBadInput, including an empty patch: "nothing to
// change" is a caller bug worth naming rather than a silent 200.
func TestQuoteAdminUpdateRejectsBadInput(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	var id string
	err := env.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO quote_requests (name, phone, description)
		VALUES ('Quoter','9876543210','A bracket') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("insert quote: %v", err)
	}

	cases := []struct {
		name  string
		body  any
		field string
	}{
		{"unknown status", map[string]any{"status": "pondering"}, "status"},
		{"negative price", map[string]any{"quotedPricePaise": -1}, "quotedPricePaise"},
		{"empty patch", map[string]any{}, "quote"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/quotes/"+id, tc.body))
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			if res.Error.Fields[tc.field] == "" {
				t.Errorf("no %s field error: %s", tc.field, res.Raw)
			}
		})
	}
}

// TestQuoteAdminListFiltersByStatus and paginates newest first.
func TestQuoteAdminListFiltersByStatus(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for i, status := range []string{"new", "new", "quoted", "accepted"} {
		if _, err := env.DB.Pool.Exec(context.Background(), `
			INSERT INTO quote_requests (name, phone, description, status, created_at)
			VALUES ('Quoter','9876543210','A bracket', $1,
			        now() - make_interval(mins => $2))`, status, 100-i); err != nil {
			t.Fatalf("insert quote: %v", err)
		}
	}

	all := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes", nil))
	all.ExpectStatus(t, http.StatusOK)
	var quotes []adminQuote
	all.DecodeData(t, &quotes)
	if len(quotes) != 4 {
		t.Fatalf("quotes = %d, want 4", len(quotes))
	}
	// Newest first: a custom request goes stale in a way a print job does not.
	if quotes[0].Status != "accepted" {
		t.Errorf("first quote status = %q, want the newest (%q)", quotes[0].Status, "accepted")
	}

	filtered := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes?status=new", nil))
	filtered.ExpectStatus(t, http.StatusOK)
	filtered.DecodeData(t, &quotes)
	if len(quotes) != 2 {
		t.Errorf("status=new matched %d, want 2", len(quotes))
	}

	bad := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes?status=pondering", nil))
	bad.ExpectStatus(t, http.StatusUnprocessableEntity)

	tooBig := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/quotes?limit=51", nil))
	tooBig.ExpectStatus(t, http.StatusUnprocessableEntity)
}

// TestQuotesAreAdminOnly: the public surface is a create and nothing else.
func TestQuotesAreAdminOnly(t *testing.T) {
	env := testsupport.NewEnv(t)
	for _, path := range []string{
		"/api/v1/admin/quotes",
		"/api/v1/admin/quotes/11111111-1111-1111-1111-111111111111",
	} {
		res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: path})
		res.ExpectStatus(t, http.StatusUnauthorized)
	}
}
