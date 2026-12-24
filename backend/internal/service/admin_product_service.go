package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

var productStatuses = map[string]bool{
	"draft": true, "active": true, "archived": true,
}

var mediaKinds = map[string]bool{
	"plain": true, "in_use": true, "in_hand": true, "scale": true, "macro": true,
}

const compareAtMessage = "The compare-at price must be higher than the price."

type AdminProductService struct {
	products   *repository.ProductRepo
	categories *repository.CategoryRepo
}

func NewAdminProductService(p *repository.ProductRepo, c *repository.CategoryRepo) *AdminProductService {
	return &AdminProductService{products: p, categories: c}
}

func (s *AdminProductService) List(ctx context.Context, f models.AdminProductFilter) (*ProductList, error) {
	fields := map[string]string{}

	f.Status = strings.TrimSpace(f.Status)
	if f.Status != "" && !productStatuses[f.Status] {
		fields["status"] = "Status must be draft, active or archived."
	}
	f.Query = strings.TrimSpace(f.Query)
	if len(f.Query) > 80 {
		fields["q"] = "That search is too long."
	}
	if f.Page < 1 {
		f.Page = 1
	}
	switch {
	case f.Limit == 0:
		f.Limit = adminPageLimit
	case f.Limit < 1 || f.Limit > maxAdminPageSize:
		fields["limit"] = fmt.Sprintf("Limit must be between 1 and %d.", maxAdminPageSize)
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	products, total, err := s.products.AdminList(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	return &ProductList{Products: products, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *AdminProductService) Get(ctx context.Context, id string) (*models.Product, error) {
	p, err := s.products.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find product: %w", err)
	}
	if p == nil {
		return nil, ErrNotFound
	}
	return p, nil
}

// Create writes a product with its variants and media. Required fields are
// required here and not only in the database, so the admin form gets a
// per-field message instead of a constraint name.
func (s *AdminProductService) Create(ctx context.Context, in models.ProductInput) (*models.Product, error) {
	if err := s.validate(ctx, &in, true); err != nil {
		return nil, err
	}

	id, err := s.products.Create(ctx, in)
	if err != nil {
		return nil, s.classify(err)
	}
	return s.Get(ctx, id)
}

// Update applies a partial change. Variants and media are replaced wholesale
// when supplied, per API_FLOW.md.
func (s *AdminProductService) Update(ctx context.Context, id string, in models.ProductInput) (*models.Product, error) {
	if err := s.validate(ctx, &in, false); err != nil {
		return nil, err
	}

	if err := s.checkCompareAtAgainstStored(ctx, id, in); err != nil {
		return nil, err
	}

	found, err := s.products.Update(ctx, id, in)
	if err != nil {
		return nil, s.classify(err)
	}
	if !found {
		return nil, ErrNotFound
	}
	return s.Get(ctx, id)
}

// checkCompareAtAgainstStored covers a PATCH that sends only one of price and
// compare-at: the other side is read from the stored product, so a lone
// change cannot leave the compare-at price at or below the price.
func (s *AdminProductService) checkCompareAtAgainstStored(ctx context.Context, id string, in models.ProductInput) error {
	if (in.CompareAtPaise != nil) == (in.PricePaise != nil) || in.ClearCompareAt {
		return nil
	}
	stored, err := s.products.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("find product: %w", err)
	}
	if stored == nil {
		return nil // Update reports the 404.
	}
	price, compare := stored.PricePaise, stored.CompareAtPaise
	if in.PricePaise != nil {
		price = *in.PricePaise
	}
	if in.CompareAtPaise != nil {
		compare = in.CompareAtPaise
	}
	if compare != nil && *compare <= price {
		return NewFieldError(map[string]string{"compareAtPaise": compareAtMessage})
	}
	return nil
}

// Delete is a soft delete: deleted_at is set and nothing is removed, because
// an order placed last month still has to render the product it bought.
func (s *AdminProductService) Delete(ctx context.Context, id string) error {
	ok, err := s.products.SoftDelete(ctx, id)
	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *AdminProductService) Restore(ctx context.Context, id string) (*models.Product, error) {
	ok, err := s.products.Restore(ctx, id)
	if err != nil {
		return nil, s.classify(err)
	}
	if !ok {
		return nil, ErrNotFound
	}
	return s.Get(ctx, id)
}

// validate checks the input and fills in a slug when the admin left it
// blank. create decides which fields are mandatory: a PATCH may legitimately
// carry one field.
func (s *AdminProductService) validate(ctx context.Context, in *models.ProductInput, create bool) error {
	fields := map[string]string{}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if !validator.InRange(name, 2, 120) {
			fields["name"] = "Enter a product name."
		}
		in.Name = &name
	} else if create {
		fields["name"] = "Enter a product name."
	}

	// An empty slug on create is derived from the name, which is what the
	// admin form expects: nobody should have to type a slug by hand.
	if create && in.Slug == nil && in.Name != nil {
		derived := validator.Slugify(*in.Name)
		in.Slug = &derived
	}
	if in.Slug != nil {
		slug := strings.ToLower(strings.TrimSpace(*in.Slug))
		if !validator.IsSlug(slug) {
			fields["slug"] = "Use lowercase letters, numbers and dashes."
		}
		in.Slug = &slug
	}

	if in.Material != nil {
		if !validMaterials[*in.Material] {
			fields["material"] = "Material must be PLA+, PETG or TPU."
		}
	} else if create {
		fields["material"] = "Material must be PLA+, PETG or TPU."
	}

	if in.Status != nil && !productStatuses[*in.Status] {
		fields["status"] = "Status must be draft, active or archived."
	}

	requirePositive(fields, "weightG", in.WeightG, create, "Enter the filament weight in grams.")
	requirePositive(fields, "printTimeMinutes", in.PrintTimeMinutes, create, "Enter the print time in minutes.")

	if in.LayerHeightMm != nil {
		if *in.LayerHeightMm <= 0 || *in.LayerHeightMm > 9.99 {
			fields["layerHeightMm"] = "Layer height must be between 0.01 and 9.99 mm."
		}
	} else if create {
		fields["layerHeightMm"] = "Enter the layer height in mm."
	}

	if in.PricePaise != nil {
		if *in.PricePaise < 0 {
			fields["pricePaise"] = "A price cannot be negative."
		}
	} else if create {
		fields["pricePaise"] = "Enter the price in paise."
	}

	if in.CompareAtPaise != nil && *in.CompareAtPaise < 0 {
		fields["compareAtPaise"] = "A compare-at price cannot be negative."
	}
	if in.CompareAtPaise != nil && in.PricePaise != nil && *in.CompareAtPaise <= *in.PricePaise {
		fields["compareAtPaise"] = compareAtMessage
	}
	if in.ExtraCostPaise != nil && *in.ExtraCostPaise < 0 {
		fields["extraCostPaise"] = "Extra cost cannot be negative."
	}
	if in.FilamentPricePerKgPaise != nil && *in.FilamentPricePerKgPaise < 0 {
		fields["filamentPricePerKgPaise"] = "A filament price cannot be negative."
	}
	if in.LeadTimeDays != nil && *in.LeadTimeDays < 0 {
		fields["leadTimeDays"] = "Lead time cannot be negative."
	}
	if in.HeatLimitC != nil && (*in.HeatLimitC < 0 || *in.HeatLimitC > 400) {
		fields["heatLimitC"] = "Enter a heat limit between 0 and 400 C."
	}
	if in.Description != nil && !validator.InRange(*in.Description, 0, 8000) {
		fields["description"] = "Keep the description under 8000 characters."
	}
	if in.DimensionsMm != nil && !validator.InRange(*in.DimensionsMm, 0, 80) {
		fields["dimensionsMm"] = "Keep the dimensions under 80 characters."
	}

	validateVariants(fields, in.Variants, create)
	validateMedia(fields, in.Media)

	// A category id that does not exist would otherwise surface as a foreign
	// key violation, which is a 500 with a constraint name in the log.
	if in.CategoryID != nil {
		cat, err := s.categories.FindByID(ctx, *in.CategoryID)
		if err != nil {
			return fmt.Errorf("find category: %w", err)
		}
		if cat == nil {
			fields["categoryId"] = "That category does not exist."
		}
	}

	if len(fields) > 0 {
		return NewFieldError(fields)
	}
	return nil
}

func validateVariants(fields map[string]string, in []models.VariantInput, create bool) {
	if in == nil {
		if create {
			fields["variants"] = "Add at least one colour."
		}
		return
	}
	if len(in) == 0 {
		fields["variants"] = "Add at least one colour."
		return
	}
	if len(in) > 20 {
		fields["variants"] = "A product can hold at most 20 colours."
		return
	}

	seen := map[string]bool{}
	for i, v := range in {
		name := strings.TrimSpace(v.ColourName)
		if !validator.InRange(name, 1, 40) {
			fields[fmt.Sprintf("variants.%d.colourName", i)] = "Name the colour."
		}
		key := strings.ToLower(name)
		if seen[key] {
			fields[fmt.Sprintf("variants.%d.colourName", i)] = "That colour is listed twice."
		}
		seen[key] = true

		if !validator.IsColourHex(v.ColourHex) {
			fields[fmt.Sprintf("variants.%d.colourHex", i)] = "Use a hex colour such as #E8E8E3."
		}
		if v.Position < 0 {
			fields[fmt.Sprintf("variants.%d.position", i)] = "Position cannot be negative."
		}
		if u := strings.TrimSpace(v.ImageURL); u != "" &&
			(len(u) > 600 || !(strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://"))) {
			fields[fmt.Sprintf("variants.%d.imageUrl", i)] = "Upload the colour image again."
		}
		if v.FilamentPricePerKgPaise != nil && *v.FilamentPricePerKgPaise < 0 {
			fields[fmt.Sprintf("variants.%d.filamentPricePerKgPaise", i)] = "A filament price cannot be negative."
		}
	}
}

func validateMedia(fields map[string]string, in []models.MediaInput) {
	if in == nil {
		return
	}
	if len(in) > 12 {
		fields["media"] = "A product can hold at most 12 images."
		return
	}
	for i, m := range in {
		if !validator.InRange(m.URL, 1, 600) {
			fields[fmt.Sprintf("media.%d.url", i)] = "An image needs a URL."
		}
		if m.Kind != "" && !mediaKinds[m.Kind] {
			fields[fmt.Sprintf("media.%d.kind", i)] =
				"Kind must be plain, in_use, in_hand, scale or macro."
		}
		if !validator.InRange(m.Alt, 0, 200) {
			fields[fmt.Sprintf("media.%d.alt", i)] = "Keep the alt text under 200 characters."
		}
		if m.Position < 0 {
			fields[fmt.Sprintf("media.%d.position", i)] = "Position cannot be negative."
		}
	}
}

func requirePositive(fields map[string]string, key string, v *int, create bool, message string) {
	switch {
	case v == nil && create:
		fields[key] = message
	case v != nil && *v <= 0:
		fields[key] = message
	}
}

// classify turns the repository's write sentinels into service sentinels. The
// handler sees only ErrConflict and renders one 409.
func (s *AdminProductService) classify(err error) error {
	switch {
	case errors.Is(err, repository.ErrSlugTaken):
		return fmt.Errorf("%w: that slug is already in use", ErrConflict)
	case errors.Is(err, repository.ErrDuplicateVariant):
		return fmt.Errorf("%w: that colour or SKU is already in use", ErrConflict)
	default:
		return fmt.Errorf("write product: %w", err)
	}
}
