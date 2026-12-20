package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
)

// maxInstagramPosts keeps the strip a strip. Past this the home page stops
// being a glance at the studio.
const maxInstagramPosts = 12

type InstagramService struct{ posts *repository.InstagramRepo }

func NewInstagramService(p *repository.InstagramRepo) *InstagramService {
	return &InstagramService{posts: p}
}

// Public is what the home page shows: active posts in order.
func (s *InstagramService) Public(ctx context.Context) ([]models.InstagramPost, error) {
	return s.posts.ListActive(ctx)
}

func (s *InstagramService) List(ctx context.Context) ([]models.InstagramPost, error) {
	return s.posts.ListAll(ctx)
}

func (s *InstagramService) Create(ctx context.Context, in models.InstagramInput) (*models.InstagramPost, error) {
	p := &models.InstagramPost{IsActive: true}
	applyPostInput(p, in)
	if err := validatePost(p); err != nil {
		return nil, err
	}
	n, err := s.posts.Count(ctx)
	if err != nil {
		return nil, fmt.Errorf("count posts: %w", err)
	}
	if n >= maxInstagramPosts {
		return nil, fmt.Errorf("%w: the strip holds %d posts. Delete one first", ErrConflict, maxInstagramPosts)
	}
	if in.Position == nil {
		p.Position = n // goes to the end
	}
	if err := s.posts.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("create post: %w", err)
	}
	return p, nil
}

func (s *InstagramService) Update(ctx context.Context, id string, in models.InstagramInput) (*models.InstagramPost, error) {
	p, err := s.posts.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get post: %w", err)
	}
	if p == nil {
		return nil, ErrNotFound
	}
	applyPostInput(p, in)
	if err := validatePost(p); err != nil {
		return nil, err
	}
	if err := s.posts.Update(ctx, p); err != nil {
		return nil, fmt.Errorf("update post: %w", err)
	}
	return p, nil
}

func (s *InstagramService) Delete(ctx context.Context, id string) error {
	ok, err := s.posts.Delete(ctx, id)
	if err != nil {
		return fmt.Errorf("delete post: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func applyPostInput(p *models.InstagramPost, in models.InstagramInput) {
	if in.ImageURL != nil {
		p.ImageURL = strings.TrimSpace(*in.ImageURL)
	}
	if in.LinkURL != nil {
		p.LinkURL = strings.TrimSpace(*in.LinkURL)
	}
	if in.Caption != nil {
		c := strings.TrimSpace(*in.Caption)
		if c == "" {
			p.Caption = nil
		} else {
			p.Caption = &c
		}
	}
	if in.Position != nil {
		p.Position = *in.Position
	}
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
}

var instagramHosts = map[string]bool{
	"instagram.com": true, "www.instagram.com": true, "instagr.am": true,
}

func validatePost(p *models.InstagramPost) error {
	f := map[string]string{}

	// The storefront puts the link in an <a href>. Only an https Instagram
	// address is accepted, so the strip cannot be turned into a link to
	// somewhere else, or into a javascript: URL.
	if u, err := url.Parse(p.LinkURL); err != nil || u.Scheme != "https" || !instagramHosts[strings.ToLower(u.Hostname())] {
		f["linkUrl"] = "Paste the link to the reel or post, starting with https://www.instagram.com/."
	}

	// Either an uploaded/pasted https image, or a path in our own /public.
	// "//host/x" is protocol-relative and would load from another site.
	switch {
	case p.ImageURL == "":
		f["imageUrl"] = "Add a cover image."
	case len(p.ImageURL) > 600:
		f["imageUrl"] = "That image address is too long."
	case strings.HasPrefix(p.ImageURL, "/") && !strings.HasPrefix(p.ImageURL, "//") && !strings.Contains(p.ImageURL, ".."):
	default:
		u, err := url.Parse(p.ImageURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			f["imageUrl"] = "Upload an image, or paste an https:// address."
		}
	}

	if p.Caption != nil && len([]rune(*p.Caption)) > 120 {
		f["caption"] = "Keep the caption under 120 characters."
	}
	if p.Position < 0 || p.Position > 1000 {
		f["position"] = "Use a position between 0 and 1000."
	}
	if len(f) > 0 {
		return NewFieldError(f)
	}
	return nil
}
