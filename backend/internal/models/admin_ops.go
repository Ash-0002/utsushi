package models

// This file holds the input shapes the admin screens post. They are separate
// from the storefront filters on purpose: the admin sees drafts, archived and
// soft-deleted rows, and a shared struct would make it easy to leak one of
// those into a public query by accident.

// OrderFilter is the parsed admin order-queue query.
type OrderFilter struct {
	Status        string
	PaymentStatus string
	// Source is the order source tag, already normalised.
	Source string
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
	// ExtraCostPaise and FilamentPricePerKgPaise are admin-only costing inputs.
	ExtraCostPaise          *int
	FilamentPricePerKgPaise *int
	ClearFilamentPricePerKg bool
	Variants                []VariantInput
	Media                   []MediaInput
}

type VariantInput struct {
	ColourName      string
	ColourHex       string
	SKU             string
	PriceDeltaPaise int
	IsAvailable     bool
	Position        int
	// ImageURL is empty when the colour has no picture of its own.
	ImageURL                string
	FilamentPricePerKgPaise *int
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

// ManualOrder is an order the owner enters by hand, for sales that did not
// come through checkout. Like NewOrder it carries no catalogue prices: a
// catalogue line is priced by the server.
type ManualOrder struct {
	Name          string
	Phone         string
	Email         string
	AddressLine1  string
	AddressLine2  string
	City          string
	State         string
	Pincode       string
	Source        string
	ShippingPaise int
	PaymentStatus string
	PaymentRef    string
	AdminNote     string
	CustomerNote  string
	// RelatedOrderID and RelationKind link a return or replacement to the
	// order it is about. Both or neither.
	RelatedOrderID string
	RelationKind   string
	Lines          []ManualOrderLine
}

// ManualOrderLine is either a catalogue line (ProductID set) or a custom one
// (Name and UnitPricePaise set).
type ManualOrderLine struct {
	ProductID string
	VariantID string
	// NoCharge prices a catalogue line at zero, for a replacement. The client
	// still sends no amount.
	NoCharge       bool
	Name           string
	UnitPricePaise int
	Quantity       int
}
