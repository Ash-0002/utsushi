package service

import (
	"context"
	"fmt"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

const (
	defaultPageLimit = 12
	maxPageLimit     = 48
	relatedCount     = 4
)

// validSorts is a fixed set. An unknown sort is a 422, not a silent default,
// so a broken caller is visible instead of quietly getting the wrong order.
var validSorts = map[string]bool{
	"newest": true, "price_asc": true, "price_desc": true, "fastest": true,
}

var validMaterials = map[string]bool{"PLA+": true, "PETG": true, "TPU": true}

type CatalogueService struct {
	products   *repository.ProductRepo
	categories *repository.CategoryRepo
}

func NewCatalogueService(p *repository.ProductRepo, c *repository.CategoryRepo) *CatalogueService {
	return &CatalogueService{products: p, categories: c}
}

func (s *CatalogueService) Categories(ctx context.Context) ([]models.Category, error) {
	return s.categories.ListActive(ctx)
}

// ProductList result carries the page meta alongside the rows so the handler
// does not recompute anything.
type ProductList struct {
	Products []models.Product
	Total    int
	Page     int
	Limit    int
}

func (s *CatalogueService) ListProducts(ctx context.Context, f models.ProductFilter) (*ProductList, error) {
	if err := normaliseFilter(&f); err != nil {
		return nil, err
	}

	products, total, err := s.products.List(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	return &ProductList{Products: products, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

// ProductDetail is a product plus the handful of related items the page shows.
type ProductDetail struct {
	Product models.Product
	Related []models.Product
}

func (s *CatalogueService) GetProduct(ctx context.Context, slug string) (*ProductDetail, error) {
	p, err := s.products.FindBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("find product: %w", err)
	}
	if p == nil {
		return nil, ErrNotFound
	}

	related, err := s.products.Related(ctx, p.CategoryID, p.ID, relatedCount)
	if err != nil {
		// A failure to load related items must not cost the customer the
		// product page itself.
		related = []models.Product{}
	}
	return &ProductDetail{Product: *p, Related: related}, nil
}

// normaliseFilter validates and clamps the parsed query string. It mutates in
// place because the caller owns the value.
func normaliseFilter(f *models.ProductFilter) error {
	fields := map[string]string{}

	if f.Sort == "" {
		f.Sort = "newest"
	} else if !validSorts[f.Sort] {
		fields["sort"] = "Sort must be newest, price_asc, price_desc or fastest."
	}

	for _, m := range f.Materials {
		if !validMaterials[m] {
			fields["material"] = "Material must be PLA+, PETG or TPU."
			break
		}
	}

	// The cart posts one id per line; 50 is well past any real cart.
	if len(f.IDs) > 50 {
		fields["ids"] = "Too many ids in one request."
	}

	// Every id becomes a bind parameter for products.id, which is a uuid.
	// Postgres refuses a malformed one outright instead of matching no rows,
	// so a stale or garbled entry in a visitor's cart is a 500 unless it is
	// caught here.
	for _, id := range f.IDs {
		if !validator.IsUUID(id) {
			fields["ids"] = "One of those product ids is not valid."
			break
		}
	}

	if f.Page < 1 {
		f.Page = 1
	}
	switch {
	case f.Limit == 0 && len(f.IDs) > 0:
		f.Limit = maxPageLimit
	case f.Limit == 0:
		f.Limit = defaultPageLimit
	case f.Limit < 1 || f.Limit > maxPageLimit:
		fields["limit"] = fmt.Sprintf("Limit must be between 1 and %d.", maxPageLimit)
	}

	if f.MinPaise != nil && *f.MinPaise < 0 {
		fields["minPaise"] = "Minimum price cannot be negative."
	}
	if f.MinPaise != nil && f.MaxPaise != nil && *f.MinPaise > *f.MaxPaise {
		fields["maxPaise"] = "Maximum price must be at least the minimum."
	}

	if len(fields) > 0 {
		return NewFieldError(fields)
	}
	return nil
}
