package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
)

var promoCodeRE = regexp.MustCompile(`^[A-Z0-9_-]{3,20}$`)

// NormalisePromoCode upper-cases and trims what a customer typed. Codes are
// case-insensitive for people and stored upper case.
func NormalisePromoCode(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// PromoService decides whether a code applies to a basket and for how much.
// The same Evaluate runs for the "Apply" preview and for the real order, so
// the preview can never promise a discount the order will not give.
type PromoService struct {
	promos *repository.PromoRepo
}

func NewPromoService(p *repository.PromoRepo) *PromoService {
	return &PromoService{promos: p}
}

// PromoOutcome is a successful evaluation.
type PromoOutcome struct {
	Applied models.PromoApplied
	Message string
}

// DiscountFor is the whole discount formula, kept pure so it can be tested
// without a database.
//
//	percent: floor(subtotal * value / 100), then capped by max_discount_paise
//	flat:    value
//
// Either way the result never exceeds the subtotal, so an order can never
// total less than its shipping. Shipping itself is never discounted.
func DiscountFor(p *models.PromoCode, subtotal int) int {
	if subtotal <= 0 {
		return 0
	}
	var d int
	switch p.Kind {
	case "percent":
		// int64 so a large subtotal times 100 cannot overflow on a 32-bit build.
		d = int(int64(subtotal) * int64(p.Value) / 100)
		if p.MaxDiscountPaise != nil && d > *p.MaxDiscountPaise {
			d = *p.MaxDiscountPaise
		}
	case "flat":
		d = p.Value
	}
	if d > subtotal {
		d = subtotal
	}
	if d < 0 {
		d = 0
	}
	return d
}

// Evaluate checks a code against a basket. A rejection is a *FieldError under
// "promoCode" with a sentence written for the customer.
//
// Missing, switched-off and not-yet-started codes all get the same answer, so
// the endpoint does not reveal which codes exist but are paused.
func (s *PromoService) Evaluate(ctx context.Context, code string, subtotal int, phone string, now time.Time) (*PromoOutcome, error) {
	code = NormalisePromoCode(code)
	if !promoCodeRE.MatchString(code) {
		return nil, promoReject("That code isn't valid.")
	}

	p, err := s.promos.FindByCode(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("find promo: %w", err)
	}
	if p == nil || !p.IsActive || (p.StartsAt != nil && now.Before(*p.StartsAt)) {
		return nil, promoReject("That code isn't valid.")
	}
	if p.ExpiresAt != nil && !now.Before(*p.ExpiresAt) {
		return nil, promoReject("That code has expired.")
	}
	if p.MaxUses != nil && p.UsedCount >= *p.MaxUses {
		return nil, promoReject("That code has been fully claimed.")
	}
	if subtotal < p.MinSubtotalPaise {
		return nil, promoReject(fmt.Sprintf("Add %s more to use this code.",
			inr(p.MinSubtotalPaise-subtotal)))
	}
	if p.OnePerPhone && phone != "" {
		used, err := s.promos.PhoneUsed(ctx, p.ID, phone)
		if err != nil {
			return nil, fmt.Errorf("promo phone check: %w", err)
		}
		if used {
			return nil, promoReject("This phone number has already used that code.")
		}
	}

	d := DiscountFor(p, subtotal)
	if d <= 0 {
		return nil, promoReject("That code doesn't apply to this order.")
	}

	return &PromoOutcome{
		Applied: models.PromoApplied{ID: p.ID, Code: p.Code, OnePerPhone: p.OnePerPhone, DiscountPaise: d},
		Message: fmt.Sprintf("%s applied: you save %s.", p.Code, inr(d)),
	}, nil
}

func promoReject(msg string) error {
	return NewFieldError(map[string]string{"promoCode": msg})
}

// inr formats paise for customer-facing sentences. Integer maths only.
func inr(paise int) string {
	if paise%100 == 0 {
		return fmt.Sprintf("₹%d", paise/100)
	}
	return fmt.Sprintf("₹%d.%02d", paise/100, paise%100)
}

// ---------------------------------------------------------------- admin ----

type AdminPromoService struct{ promos *repository.PromoRepo }

func NewAdminPromoService(p *repository.PromoRepo) *AdminPromoService {
	return &AdminPromoService{promos: p}
}

func (s *AdminPromoService) List(ctx context.Context) ([]models.PromoCode, error) {
	return s.promos.List(ctx)
}

func (s *AdminPromoService) Create(ctx context.Context, in models.PromoInput) (*models.PromoCode, error) {
	p := &models.PromoCode{OnePerPhone: true, IsActive: true}
	if in.Code != nil {
		p.Code = NormalisePromoCode(*in.Code)
	}
	applyPromoInput(p, in)
	if err := validatePromo(p, true); err != nil {
		return nil, err
	}
	if err := s.promos.Create(ctx, p); err != nil {
		return nil, mapPromoWriteErr(err)
	}
	return p, nil
}

func (s *AdminPromoService) Update(ctx context.Context, id string, in models.PromoInput) (*models.PromoCode, error) {
	p, err := s.promos.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get promo: %w", err)
	}
	if p == nil {
		return nil, ErrNotFound
	}
	applyPromoInput(p, in)
	if err := validatePromo(p, false); err != nil {
		return nil, err
	}
	if err := s.promos.Update(ctx, p); err != nil {
		return nil, mapPromoWriteErr(err)
	}
	return p, nil
}

// Delete only works for a code no order has used. A used code is switched
// off instead, so past orders keep their history.
func (s *AdminPromoService) Delete(ctx context.Context, id string) error {
	ok, err := s.promos.Delete(ctx, id)
	if err != nil {
		return mapPromoWriteErr(err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func mapPromoWriteErr(err error) error {
	switch {
	case errIs(err, repository.ErrPromoCodeTaken):
		return NewFieldError(map[string]string{"code": "That code already exists."})
	case errIs(err, repository.ErrPromoInUse):
		return fmt.Errorf("%w: orders have used this code, so switch it off instead of deleting it", ErrConflict)
	case errIs(err, repository.ErrPromoBelowUsed):
		return NewFieldError(map[string]string{"maxUses": "That is fewer than the times it has already been used."})
	}
	return fmt.Errorf("write promo: %w", err)
}

func applyPromoInput(p *models.PromoCode, in models.PromoInput) {
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if d == "" {
			p.Description = nil
		} else {
			p.Description = &d
		}
	}
	if in.Kind != nil {
		p.Kind = *in.Kind
	}
	if in.Value != nil {
		p.Value = *in.Value
	}
	if in.MinSubtotalPaise != nil {
		p.MinSubtotalPaise = *in.MinSubtotalPaise
	}
	if in.OnePerPhone != nil {
		p.OnePerPhone = *in.OnePerPhone
	}
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
	if in.MaxDiscountPaise != nil {
		p.MaxDiscountPaise = in.MaxDiscountPaise
	}
	if in.StartsAt != nil {
		p.StartsAt = in.StartsAt
	}
	if in.ExpiresAt != nil {
		p.ExpiresAt = in.ExpiresAt
	}
	if in.MaxUses != nil {
		p.MaxUses = in.MaxUses
	}
	for field := range in.Clear {
		switch field {
		case "startsAt":
			p.StartsAt = nil
		case "expiresAt":
			p.ExpiresAt = nil
		case "maxUses":
			p.MaxUses = nil
		case "maxDiscountPaise":
			p.MaxDiscountPaise = nil
		}
	}
}

const maxFlatDiscountPaise = 10_000_000 // ₹1,00,000: a typo guard, not a business rule

func validatePromo(p *models.PromoCode, create bool) error {
	f := map[string]string{}
	if create && !promoCodeRE.MatchString(p.Code) {
		f["code"] = "Use 3 to 20 letters, numbers, - or _."
	}
	switch p.Kind {
	case "percent":
		if p.Value < 1 || p.Value > 100 {
			f["value"] = "A percentage must be between 1 and 100."
		}
	case "flat":
		if p.Value < 100 || p.Value > maxFlatDiscountPaise {
			f["value"] = "Enter an amount between ₹1 and ₹1,00,000."
		}
		if p.MaxDiscountPaise != nil {
			f["maxDiscountPaise"] = "A cap only applies to percentage codes."
		}
	default:
		f["kind"] = "Choose percent or flat."
	}
	if p.MaxDiscountPaise != nil && *p.MaxDiscountPaise <= 0 {
		f["maxDiscountPaise"] = "Enter a cap above zero, or leave it empty."
	}
	if p.MinSubtotalPaise < 0 {
		f["minSubtotalPaise"] = "The minimum cannot be negative."
	}
	if p.MaxUses != nil && *p.MaxUses <= 0 {
		f["maxUses"] = "Enter a number above zero, or leave it empty for no limit."
	}
	if p.StartsAt != nil && p.ExpiresAt != nil && !p.ExpiresAt.After(*p.StartsAt) {
		f["expiresAt"] = "The end must be after the start."
	}
	if p.Description != nil && len(*p.Description) > 160 {
		f["description"] = "Keep the note under 160 characters."
	}
	if len(f) > 0 {
		return NewFieldError(f)
	}
	return nil
}

func errIs(err, target error) bool { return errors.Is(err, target) }
