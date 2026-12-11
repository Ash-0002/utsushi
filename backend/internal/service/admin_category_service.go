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

type AdminCategoryService struct {
	categories *repository.CategoryRepo
	products   *repository.ProductRepo
}

func NewAdminCategoryService(c *repository.CategoryRepo, p *repository.ProductRepo) *AdminCategoryService {
	return &AdminCategoryService{categories: c, products: p}
}

// List includes inactive categories: the admin needs to see the one it has
// switched off in order to switch it back on.
func (s *AdminCategoryService) List(ctx context.Context) ([]models.Category, error) {
	cats, err := s.categories.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return cats, nil
}

func (s *AdminCategoryService) Get(ctx context.Context, id string) (*models.Category, error) {
	cat, err := s.categories.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find category: %w", err)
	}
	if cat == nil {
		return nil, ErrNotFound
	}
	return cat, nil
}

func (s *AdminCategoryService) Create(ctx context.Context, in models.CategoryInput) (*models.Category, error) {
	if err := validateCategory(&in, true); err != nil {
		return nil, err
	}
	id, err := s.categories.Create(ctx, in)
	if err != nil {
		if errors.Is(err, repository.ErrSlugTaken) {
			return nil, fmt.Errorf("%w: that slug is already in use", ErrConflict)
		}
		return nil, fmt.Errorf("create category: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *AdminCategoryService) Update(ctx context.Context, id string, in models.CategoryInput) (*models.Category, error) {
	if err := validateCategory(&in, false); err != nil {
		return nil, err
	}
	found, err := s.categories.Update(ctx, id, in)
	if err != nil {
		if errors.Is(err, repository.ErrSlugTaken) {
			return nil, fmt.Errorf("%w: that slug is already in use", ErrConflict)
		}
		return nil, fmt.Errorf("update category: %w", err)
	}
	if !found {
		return nil, ErrNotFound
	}
	return s.Get(ctx, id)
}

// Delete refuses while live products still point at the category.
//
// The foreign key is ON DELETE SET NULL, so the database would accept the
// delete and quietly strand every product in it. Refusing with a 409 forces
// the reassignment to be a decision rather than an accident.
func (s *AdminCategoryService) Delete(ctx context.Context, id string) error {
	cat, err := s.categories.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("find category: %w", err)
	}
	if cat == nil {
		return ErrNotFound
	}

	inUse, err := s.products.CountLiveInCategory(ctx, id)
	if err != nil {
		return fmt.Errorf("count products: %w", err)
	}
	if inUse > 0 {
		return fmt.Errorf("%w: %d product(s) still use this category", ErrConflict, inUse)
	}

	ok, err := s.categories.Delete(ctx, id)
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func validateCategory(in *models.CategoryInput, create bool) error {
	fields := map[string]string{}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if !validator.InRange(name, 2, 60) {
			fields["name"] = "Enter a category name."
		}
		in.Name = &name
	} else if create {
		fields["name"] = "Enter a category name."
	}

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

	if in.Description != nil && !validator.InRange(*in.Description, 0, 400) {
		fields["description"] = "Keep the description under 400 characters."
	}
	if in.Position != nil && (*in.Position < 0 || *in.Position > 999) {
		fields["position"] = "Position must be between 0 and 999."
	}

	if len(fields) > 0 {
		return NewFieldError(fields)
	}
	return nil
}
