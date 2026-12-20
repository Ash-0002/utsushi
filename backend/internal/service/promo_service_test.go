package service

import (
	"strings"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
)

func intp(n int) *int { return &n }

func TestDiscountFor(t *testing.T) {
	cases := []struct {
		name     string
		p        models.PromoCode
		subtotal int
		want     int
	}{
		{"10 percent", models.PromoCode{Kind: "percent", Value: 10}, 129900, 12990},
		{"percent rounds down, never up", models.PromoCode{Kind: "percent", Value: 15}, 9999, 1499},
		{"percent respects the cap", models.PromoCode{Kind: "percent", Value: 20, MaxDiscountPaise: intp(30000)}, 400000, 30000},
		{"percent under the cap is untouched", models.PromoCode{Kind: "percent", Value: 20, MaxDiscountPaise: intp(30000)}, 50000, 10000},
		{"flat", models.PromoCode{Kind: "flat", Value: 20000}, 100000, 20000},
		{"flat never exceeds the subtotal", models.PromoCode{Kind: "flat", Value: 50000}, 30000, 30000},
		{"100 percent is the whole subtotal, not more", models.PromoCode{Kind: "percent", Value: 100}, 45000, 45000},
		{"empty basket", models.PromoCode{Kind: "flat", Value: 1000}, 0, 0},
		{"unknown kind gives nothing", models.PromoCode{Kind: "bogus", Value: 10}, 10000, 0},
		{"huge subtotal does not overflow", models.PromoCode{Kind: "percent", Value: 99}, 2_000_000_000, 1_980_000_000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DiscountFor(&c.p, c.subtotal); got != c.want {
				t.Fatalf("DiscountFor = %d, want %d", got, c.want)
			}
		})
	}
}

func TestNormalisePromoCode(t *testing.T) {
	if got := NormalisePromoCode("  welcome10 \n"); got != "WELCOME10" {
		t.Fatalf("got %q", got)
	}
}

func TestValidatePromo(t *testing.T) {
	good := func() *models.PromoCode {
		return &models.PromoCode{Code: "WELCOME10", Kind: "percent", Value: 10, OnePerPhone: true}
	}
	if err := validatePromo(good(), true); err != nil {
		t.Fatalf("a good code was refused: %v", err)
	}

	bad := map[string]func(p *models.PromoCode){
		"code":             func(p *models.PromoCode) { p.Code = "no" },
		"value":            func(p *models.PromoCode) { p.Value = 101 },
		"kind":             func(p *models.PromoCode) { p.Kind = "bogus" },
		"maxDiscountPaise": func(p *models.PromoCode) { p.Kind = "flat"; p.Value = 5000; p.MaxDiscountPaise = intp(100) },
		"maxUses":          func(p *models.PromoCode) { p.MaxUses = intp(0) },
		"expiresAt": func(p *models.PromoCode) {
			now := time.Now()
			p.StartsAt, p.ExpiresAt = &now, &now
		},
		"minSubtotalPaise": func(p *models.PromoCode) { p.MinSubtotalPaise = -1 },
	}
	for field, mutate := range bad {
		p := good()
		mutate(p)
		err := validatePromo(p, true)
		fe, ok := err.(*FieldError)
		if !ok {
			t.Errorf("%s: want a field error, got %v", field, err)
			continue
		}
		if _, has := fe.Fields[field]; !has {
			t.Errorf("%s: error did not name the field: %v", field, fe.Fields)
		}
	}

	// A flat value below ₹1 is almost certainly rupees typed where paise go.
	p := good()
	p.Kind, p.Value = "flat", 50
	if err := validatePromo(p, true); err == nil {
		t.Error("flat 50 paise should be refused")
	}
}

func TestValidatePostLinksAndImages(t *testing.T) {
	ok := func(img, link string) *models.InstagramPost {
		return &models.InstagramPost{ImageURL: img, LinkURL: link}
	}
	if err := validatePost(ok("/reels/a.webp", "https://www.instagram.com/reel/abc/")); err != nil {
		t.Fatalf("a good post was refused: %v", err)
	}
	if err := validatePost(ok("https://pub-x.r2.dev/social/2026/12/a.webp", "https://instagram.com/p/xyz")); err != nil {
		t.Fatalf("an uploaded image was refused: %v", err)
	}

	badLinks := []string{
		"javascript:alert(1)", "http://www.instagram.com/p/x", "https://evil.example/p/x",
		"https://instagram.com.evil.example/p/x", "https://www.instagram.com@evil.example/", "",
	}
	for _, l := range badLinks {
		err := validatePost(ok("/reels/a.webp", l))
		fe, isFE := err.(*FieldError)
		if !isFE || fe.Fields["linkUrl"] == "" {
			t.Errorf("link %q should be refused, got %v", l, err)
		}
	}
	badImages := []string{"", "//evil.example/x.png", "http://x.test/a.png", "javascript:alert(1)", "/../etc/passwd", "data:image/png;base64,AAAA"}
	for _, i := range badImages {
		err := validatePost(ok(i, "https://www.instagram.com/p/x"))
		fe, isFE := err.(*FieldError)
		if !isFE || fe.Fields["imageUrl"] == "" {
			t.Errorf("image %q should be refused, got %v", i, err)
		}
	}
	long := strings.Repeat("a", 121)
	p := ok("/reels/a.webp", "https://www.instagram.com/p/x")
	p.Caption = &long
	if err := validatePost(p); err == nil {
		t.Error("an over-long caption should be refused")
	}
}
