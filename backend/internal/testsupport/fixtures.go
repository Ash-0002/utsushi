package testsupport

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// TestAdminPassword is the password every seeded admin account gets. It is a
// test value and is long enough to pass ValidatePasswordStrength's 12
// character floor, which the change-password path enforces.
const TestAdminPassword = "test-password-not-real"

// SeedAdmin inserts an active owner account and returns its id.
//
// The hash is generated at bcrypt.MinCost on purpose. Verification does not
// care what cost a hash was produced at, so the real
// bcrypt.CompareHashAndPassword path is still exercised, and the suite does
// not spend a quarter of a second per account proving that cost 12 is slow.
func (e *Env) SeedAdmin(t *testing.T, email, name string) string {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(TestAdminPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}

	var id string
	err = e.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO admin_users (email, name, password_hash)
		VALUES ($1, $2, $3) RETURNING id`, email, name, string(hash)).Scan(&id)
	if err != nil {
		t.Fatalf("seed admin %s: %v", email, err)
	}
	return id
}

// AdminSession holds the cookies a signed-in admin carries.
type AdminSession struct {
	UserID  string
	Email   string
	Cookies []*http.Cookie
}

// LoginAdmin seeds an account if needed and signs it in through the real
// login endpoint, so every authenticated test exercises the same cookie path
// a browser would.
func (e *Env) LoginAdmin(t *testing.T, email string) *AdminSession {
	t.Helper()

	var id string
	err := e.DB.Pool.QueryRow(context.Background(),
		`SELECT id FROM admin_users WHERE email = $1`, email).Scan(&id)
	if err != nil {
		id = e.SeedAdmin(t, email, "Test Owner")
	}

	res := e.Do(t, Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/login",
		Body: map[string]string{
			"email":    email,
			"password": TestAdminPassword,
		},
	})
	res.ExpectStatus(t, http.StatusOK)

	return &AdminSession{UserID: id, Email: email, Cookies: res.Cookies}
}

// AsAdmin returns a Request pre-loaded with the session cookies.
func (s *AdminSession) AsAdmin(method, path string, body any) Request {
	return Request{Method: method, Path: path, Body: body, Cookies: s.Cookies}
}

// SeedCategory inserts an active category and returns its id.
func (e *Env) SeedCategory(t *testing.T, slug, name string) string {
	t.Helper()
	var id string
	err := e.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO categories (slug, name) VALUES ($1, $2) RETURNING id`,
		slug, name).Scan(&id)
	if err != nil {
		t.Fatalf("seed category %s: %v", slug, err)
	}
	return id
}

// SeededProduct is a product plus the variant ids a checkout needs.
type SeededProduct struct {
	ID         string
	Slug       string
	PricePaise int
	// Variants maps a colour name to its id.
	Variants map[string]string
}

// VariantSpec describes one colour to seed.
type VariantSpec struct {
	ColourName      string
	ColourHex       string
	PriceDeltaPaise int
	IsAvailable     bool
}

// ProductSpec is the minimum a seeded product needs. Fields left at zero get
// values that satisfy the CHECK constraints in migration 0003, so a test only
// states what it actually cares about — usually just the price.
type ProductSpec struct {
	Slug         string
	Name         string
	CategoryID   *string
	Material     string
	PricePaise   int
	LeadTimeDays int
	Status       string
	Variants     []VariantSpec
}

// SeedProduct inserts a product with its variants directly, bypassing the
// admin API. Pricing tests must not depend on the admin write path being
// correct: if both were wrong in the same direction the test would pass.
func (e *Env) SeedProduct(t *testing.T, spec ProductSpec) SeededProduct {
	t.Helper()
	ctx := context.Background()

	if spec.Name == "" {
		spec.Name = "Test product " + spec.Slug
	}
	if spec.Material == "" {
		spec.Material = "PLA+"
	}
	if spec.Status == "" {
		spec.Status = "active"
	}
	if spec.LeadTimeDays == 0 {
		spec.LeadTimeDays = 4
	}
	if spec.Variants == nil {
		spec.Variants = []VariantSpec{
			{ColourName: "Bone", ColourHex: "#E8E8E3", IsAvailable: true},
		}
	}

	var id string
	err := e.DB.Pool.QueryRow(ctx, `
		INSERT INTO products
		    (slug, category_id, name, material, layer_height_mm, weight_g,
		     print_time_minutes, price_paise, lead_time_days, status)
		VALUES ($1,$2,$3,$4,0.24,66,242,$5,$6,$7)
		RETURNING id`,
		spec.Slug, spec.CategoryID, spec.Name, spec.Material,
		spec.PricePaise, spec.LeadTimeDays, spec.Status).Scan(&id)
	if err != nil {
		t.Fatalf("seed product %s: %v", spec.Slug, err)
	}

	out := SeededProduct{
		ID:         id,
		Slug:       spec.Slug,
		PricePaise: spec.PricePaise,
		Variants:   map[string]string{},
	}
	for i, v := range spec.Variants {
		if v.ColourHex == "" {
			v.ColourHex = "#E8E8E3"
		}
		var vid string
		err := e.DB.Pool.QueryRow(ctx, `
			INSERT INTO product_variants
			    (product_id, colour_name, colour_hex, price_delta_paise,
			     is_available, position)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			id, v.ColourName, v.ColourHex, v.PriceDeltaPaise,
			v.IsAvailable, i).Scan(&vid)
		if err != nil {
			t.Fatalf("seed variant %s/%s: %v", spec.Slug, v.ColourName, err)
		}
		out.Variants[v.ColourName] = vid
	}
	return out
}

// SetSettings writes settings rows straight to the table.
//
// Pricing tests set the shipping numbers explicitly rather than relying on
// the seeded values, because a migration that changes the free-shipping
// threshold (0009 did exactly that) must not silently change what a money
// assertion means.
func (e *Env) SetSettings(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		_, err := e.DB.Pool.Exec(context.Background(), `
			INSERT INTO settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, k, v)
		if err != nil {
			t.Fatalf("set setting %s: %v", k, err)
		}
	}
}

// OrderRow is the stored money and status of one order, read back with a
// query of this package's own rather than through the API, so an assertion is
// about what is in the table and not about what the handler chose to render.
type OrderRow struct {
	ID            string
	OrderNumber   string
	SubtotalPaise int
	ShippingPaise int
	TotalPaise    int
	Status        string
	PaymentStatus string
}

// OrderByNumber reads one order's stored amounts.
func (e *Env) OrderByNumber(t *testing.T, number string) OrderRow {
	t.Helper()
	var o OrderRow
	err := e.DB.Pool.QueryRow(context.Background(), `
		SELECT id, order_number, subtotal_paise, shipping_paise, total_paise,
		       status, payment_status
		  FROM orders WHERE order_number = $1`, number).Scan(
		&o.ID, &o.OrderNumber, &o.SubtotalPaise, &o.ShippingPaise,
		&o.TotalPaise, &o.Status, &o.PaymentStatus)
	if err != nil {
		t.Fatalf("read order %s: %v", number, err)
	}
	return o
}

// CountRows is the blunt instrument several tests need: "is there exactly one
// order?" is the whole of the idempotency assertion.
func (e *Env) CountRows(t *testing.T, table string, where string, args ...any) int {
	t.Helper()
	// table and where are written by this package's own tests, never by a
	// request body. No caller passes user input here.
	q := fmt.Sprintf(`SELECT count(*) FROM %s`, table)
	if where != "" {
		q += " WHERE " + where
	}
	var n int
	if err := e.DB.Pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// CheckoutBody builds a valid POST /orders body for the given lines. The
// customer details are fixed so a test only varies what it is testing.
func CheckoutBody(lines ...map[string]any) map[string]any {
	return map[string]any{
		"customer": map[string]any{
			"name":         "Test Buyer",
			"phone":        "9876543210",
			"email":        "buyer@example.com",
			"addressLine1": "12 Test Street",
			"addressLine2": "Near the test park",
			"city":         "Noida",
			"state":        "Uttar Pradesh",
			"pincode":      "201301",
		},
		"items":   lines,
		"channel": "web",
	}
}

// Line is one checkout line.
func Line(productID, variantID string, qty int) map[string]any {
	return map[string]any{
		"productId": productID,
		"variantId": variantID,
		"quantity":  qty,
	}
}
