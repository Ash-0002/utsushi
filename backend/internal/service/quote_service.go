package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/storage"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

const (
	maxQuoteQuantity = 1000
	quotePageLimit   = 20
	maxQuotePageSize = 50
	maxReferenceKeys = 4
)

// The vocabularies below mirror the CHECK constraints in migration 0005. They
// are repeated here so a bad value is a 422 with a sentence the customer can
// act on, rather than a 500 from a constraint violation.
var (
	quoteMaterials = map[string]bool{
		"PLA+": true, "PETG": true, "TPU": true, "unsure": true,
	}
	quoteFinishes = map[string]bool{
		"draft": true, "standard": true, "fine": true,
	}
	quoteStatuses = map[string]bool{
		"new": true, "quoted": true, "accepted": true,
		"declined": true, "expired": true,
	}
)

type QuoteService struct {
	quotes *repository.QuoteRepo
	// files signs reads of customer uploads for the admin screen. May be nil
	// or disabled: quotes still work, the file link is just absent.
	files *UploadService
	// alerts emails the owner when a quote arrives. Nil, or configured
	// without an API key, means no email and nothing else changes.
	alerts notify.Sender
	// adminBaseURL is where the alert's "quote it" link points.
	adminBaseURL string
	log          *slog.Logger
}

func NewQuoteService(q *repository.QuoteRepo, files *UploadService,
	alerts notify.Sender, adminBaseURL string, log *slog.Logger) *QuoteService {
	return &QuoteService{quotes: q, files: files, alerts: alerts, adminBaseURL: adminBaseURL, log: log}
}

// Create validates and stores a custom-print request.
//
// The one rule worth naming: a request needs either a description or an
// uploaded model file. "Can you print this?" with neither is not a request
// anyone can quote, and the database says so too
// (quotes_body_check in migration 0005).
func (s *QuoteService) Create(ctx context.Context, in models.NewQuote) (*models.Quote, error) {
	fields := map[string]string{}

	in.Name = strings.TrimSpace(in.Name)
	if !validator.InRange(in.Name, 2, 80) {
		fields["name"] = "Enter your full name."
	}

	in.Phone = validator.NormalisePhone(in.Phone)
	if !validator.IsPhone(in.Phone) {
		fields["phone"] = "Enter a 10-digit mobile number we can reach on WhatsApp."
	}

	if in.Email = strings.TrimSpace(in.Email); in.Email != "" {
		if !strings.Contains(in.Email, "@") || !validator.InRange(in.Email, 5, 120) {
			fields["email"] = "That email address does not look right."
		}
	}

	in.Description = strings.TrimSpace(in.Description)
	in.FileKey = strings.TrimSpace(in.FileKey)
	switch {
	case in.Description == "" && in.FileKey == "":
		fields["description"] = "Describe what you need, or attach a model file."
	case in.Description != "" && !validator.InRange(in.Description, 0, 2000):
		fields["description"] = "Keep the description under 2000 characters."
	}

	if in.Material = strings.TrimSpace(in.Material); in.Material == "" {
		in.Material = "unsure"
	}
	if !quoteMaterials[in.Material] {
		fields["material"] = "Material must be PLA+, PETG, TPU or unsure."
	}

	if in.Finish = strings.TrimSpace(in.Finish); in.Finish == "" {
		in.Finish = "standard"
	}
	if !quoteFinishes[in.Finish] {
		fields["finish"] = "Finish must be draft, standard or fine."
	}

	if in.Quantity == 0 {
		in.Quantity = 1
	}
	if in.Quantity < 1 || in.Quantity > maxQuoteQuantity {
		fields["quantity"] = fmt.Sprintf("Quantity must be between 1 and %d.", maxQuoteQuantity)
	}

	if in.ColourName = strings.TrimSpace(in.ColourName); !validator.InRange(in.ColourName, 0, 40) {
		fields["colourName"] = "Keep the colour under 40 characters."
	}

	var neededBy *time.Time
	if raw := strings.TrimSpace(in.NeededBy); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			fields["neededBy"] = "Use a date like 2026-12-24."
		} else {
			neededBy = &parsed
		}
	}

	// A key is only ever one we issued. See storage.IsQuoteModelKey.
	if in.FileKey != "" && !storage.IsQuoteModelKey(in.FileKey) && !storage.IsQuoteImageKey(in.FileKey) {
		fields["fileKey"] = "That file reference does not look right. Please upload it again."
	}
	if len(in.ReferenceKeys) > maxReferenceKeys {
		fields["referenceKeys"] = fmt.Sprintf("Up to %d photos.", maxReferenceKeys)
	}
	for _, k := range in.ReferenceKeys {
		if !storage.IsQuoteImageKey(k) {
			fields["referenceKeys"] = "A photo reference does not look right. Please upload it again."
			break
		}
	}

	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	q := &models.Quote{
		Name:        in.Name,
		Phone:       in.Phone,
		Email:       optional(in.Email),
		Description: in.Description,
		Material:    in.Material,
		ColourName:  optional(in.ColourName),
		Finish:      in.Finish,
		Quantity:    in.Quantity,
		NeededBy:    neededBy,
		FileURL:     optional(in.FileKey),
		FileName:    optional(in.FileName),

		ReferenceImageURLs: append([]string{}, in.ReferenceKeys...),
	}
	if in.FileSizeBytes > 0 {
		size := in.FileSizeBytes
		q.FileSizeBytes = &size
	}

	if err := s.quotes.Create(ctx, q); err != nil {
		return nil, fmt.Errorf("create quote: %w", err)
	}

	// The row is committed. The email is best effort and cannot fail the call.
	s.notifyQuoteReceived(ctx, q)
	return q, nil
}

// QuoteList carries the page meta beside the rows, like ProductList.
type QuoteList struct {
	Quotes []models.Quote
	Total  int
	Page   int
	Limit  int
}

func (s *QuoteService) List(ctx context.Context, f models.QuoteFilter) (*QuoteList, error) {
	fields := map[string]string{}

	if f.Status != "" && !quoteStatuses[f.Status] {
		fields["status"] = "Unknown quote status."
	}
	if f.Page < 1 {
		f.Page = 1
	}
	switch {
	case f.Limit == 0:
		f.Limit = quotePageLimit
	case f.Limit < 1 || f.Limit > maxQuotePageSize:
		fields["limit"] = fmt.Sprintf("Limit must be between 1 and %d.", maxQuotePageSize)
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	quotes, total, err := s.quotes.List(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("list quotes: %w", err)
	}
	for i := range quotes {
		stripKeys(&quotes[i])
	}
	return &QuoteList{Quotes: quotes, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *QuoteService) Get(ctx context.Context, id string) (*models.Quote, error) {
	q, err := s.quotes.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find quote: %w", err)
	}
	if q == nil {
		return nil, ErrNotFound
	}
	s.signReads(q)
	return q, nil
}

// signReads swaps stored keys for 15-minute read links. If storage is off or
// a key is not ours the field is simply dropped: the admin sees "no file"
// rather than a broken link, and nothing unsigned ever leaves the server.
func (s *QuoteService) signReads(q *models.Quote) {
	sign := func(key string) string {
		if s.files == nil || !s.files.Enabled() {
			return ""
		}
		u, err := s.files.ReadURL(key)
		if err != nil {
			return ""
		}
		return u
	}
	if q.FileURL != nil {
		if u := sign(*q.FileURL); u != "" {
			q.FileURL = &u
		} else {
			q.FileURL = nil
		}
	}
	urls := make([]string, 0, len(q.ReferenceImageURLs))
	for _, k := range q.ReferenceImageURLs {
		if u := sign(k); u != "" {
			urls = append(urls, u)
		}
	}
	q.ReferenceImageURLs = urls
}

// stripKeys is the list view: names and counts are useful, storage keys are
// not, and signing 50 rows per page would be wasteful.
func stripKeys(q *models.Quote) {
	q.FileURL = nil
	q.ReferenceImageURLs = []string{}
}

// Update applies the owner's reply: a status, a price, a private note.
func (s *QuoteService) Update(ctx context.Context, id string, p models.QuotePatch) (*models.Quote, error) {
	fields := map[string]string{}

	if p.Status != nil {
		status := strings.TrimSpace(*p.Status)
		if !quoteStatuses[status] {
			fields["status"] = "Status must be new, quoted, accepted, declined or expired."
		}
		p.Status = &status
	}
	if p.QuotedPricePaise != nil && *p.QuotedPricePaise < 0 {
		fields["quotedPricePaise"] = "A price cannot be negative."
	}
	if p.AdminNote != nil && !validator.InRange(*p.AdminNote, 0, 2000) {
		fields["adminNote"] = "Keep the note under 2000 characters."
	}
	if p.Status == nil && p.QuotedPricePaise == nil && p.AdminNote == nil {
		fields["quote"] = "Nothing to change."
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	q, err := s.quotes.Update(ctx, id, p)
	if err != nil {
		return nil, fmt.Errorf("update quote: %w", err)
	}
	if q == nil {
		return nil, ErrNotFound
	}
	stripKeys(q)
	return q, nil
}
