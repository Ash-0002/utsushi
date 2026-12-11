package models

// This file holds the input shapes the admin screens post. They are separate
// from the storefront filters on purpose: the admin sees drafts, archived and
// soft-deleted rows, and a shared struct would make it easy to leak one of
// those into a public query by accident.

// OrderFilter is the parsed admin order-queue query.
type OrderFilter struct {
	Status        string
	PaymentStatus string
	// Query matches an order number or a phone number.
	Query string
	Page  int
	Limit int
}

func (f OrderFilter) Offset() int { return (f.Page - 1) * f.Limit }

// AdminProductFilter lists the catalogue as the owner sees it.
type AdminProductFilter struct {
	Status string
	Query  string
	Page   int
	Limit  int
}

func (f AdminProductFilter) Offset() int { return (f.Page - 1) * f.Limit }

// ProductInput is a create or a full/partial update. Every field is a pointer
// so PATCH can tell "set this to zero" from "do not touch it" — a product
// whose price should become 0 and a product whose price is absent are
// different requests.
//
// Variants and Media are replaced wholesale when non-nil, per API_FLOW.md.
type ProductInput struct {
	Slug             *string
	CategoryID       *string
	ClearCategory    bool
	ClearHeatLimit   bool
	ClearCompareAt   bool
	Name             *string
	Description      *string
	Material         *string
	LayerHeightMm    *float64
	WeightG          *int
	PrintTimeMinutes *int
	DimensionsMm     *string
	HeatLimitC       *int
	PricePaise       *int
	CompareAtPaise   *int
	LeadTimeDays     *int
	IsMadeToOrder    *bool
	Status           *string
	Position         *int
	Variants         []VariantInput
	Media            []MediaInput
}

type VariantInput struct {
	ColourName      string
	ColourHex       string
	SKU             string
	PriceDeltaPaise int
	IsAvailable     bool
	Position        int
}

type MediaInput struct {
	URL      string
	Alt      string
	Kind     string
	Width    *int
	Height   *int
	Position int
}

// CategoryInput is a create or a partial update, same pointer rule.
type CategoryInput struct {
	Slug        *string
	Name        *string
	Description *string
	Position    *int
	IsActive    *bool
}
