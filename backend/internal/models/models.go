// Package models holds plain structs mirroring the database tables. They carry
// no behaviour and no framework types.
package models

import "time"

type Category struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Position     int       `json:"position"`
	IsActive     bool      `json:"isActive"`
	ProductCount int       `json:"productCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Product mirrors the products table. The spec fields are not decoration:
// they are rendered on every card and are the shop's differentiator.
type Product struct {
	ID               string     `json:"id"`
	Slug             string     `json:"slug"`
	CategoryID       *string    `json:"categoryId"`
	CategorySlug     *string    `json:"categorySlug,omitempty"`
	CategoryName     *string    `json:"categoryName,omitempty"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	Material         string     `json:"material"`
	LayerHeightMm    float64    `json:"layerHeightMm"`
	WeightG          int        `json:"weightG"`
	PrintTimeMinutes int        `json:"printTimeMinutes"`
	DimensionsMm     string     `json:"dimensionsMm"`
	HeatLimitC       *int       `json:"heatLimitC"`
	PricePaise       int        `json:"pricePaise"`
	CompareAtPaise   *int       `json:"compareAtPaise"`
	LeadTimeDays     int        `json:"leadTimeDays"`
	IsMadeToOrder    bool       `json:"isMadeToOrder"`
	Status           string     `json:"status"`
	Position         int        `json:"position"`
	Variants         []Variant  `json:"variants"`
	Media            []Media    `json:"media"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	DeletedAt        *time.Time `json:"-"`

	// Costing inputs are private to the admin. They are tagged json:"-" so the
	// public API cannot emit them even by accident; the admin handler adds
	// them back in its own response shape.
	ExtraCostPaise          int  `json:"-"`
	FilamentPricePerKgPaise *int `json:"-"`
}

// Thumbnail returns the first image by position, or nil when the product has
// none yet. The card falls back to a placeholder slot.
func (p Product) Thumbnail() *Media {
	if len(p.Media) == 0 {
		return nil
	}
	return &p.Media[0]
}

type Variant struct {
	ID              string  `json:"id"`
	ProductID       string  `json:"-"`
	ColourName      string  `json:"colourName"`
	ColourHex       string  `json:"colourHex"`
	SKU             *string `json:"sku,omitempty"`
	PriceDeltaPaise int     `json:"priceDeltaPaise"`
	IsAvailable     bool    `json:"isAvailable"`
	Position        int     `json:"position"`
	// ImageURL is the one picture shown when this colour is selected.
	ImageURL *string `json:"imageUrl"`
	// FilamentPricePerKgPaise overrides the product's filament price for this
	// colour. Admin only, so it never reaches the public JSON.
	FilamentPricePerKgPaise *int `json:"-"`
}

type Media struct {
	ID        string `json:"id"`
	ProductID string `json:"-"`
	URL       string `json:"url"`
	Alt       string `json:"alt"`
	Kind      string `json:"kind"`
	Width     *int   `json:"width,omitempty"`
	Height    *int   `json:"height,omitempty"`
	Position  int    `json:"position"`
}

// ProductFilter is the parsed, validated form of the /products query string.
type ProductFilter struct {
	// IDs serves the cart, which stores product ids rather than slugs.
	IDs           []string
	CategorySlugs []string
	Materials     []string
	Colour        string
	MinPaise      *int
	MaxPaise      *int
	Sort          string
	Page          int
	Limit         int
}

func (f ProductFilter) Offset() int { return (f.Page - 1) * f.Limit }

// Order mirrors the orders table. There is no user id: checkout is guest-only.
type Order struct {
	ID            string  `json:"id"`
	OrderNumber   string  `json:"orderNumber"`
	CustomerName  string  `json:"customerName"`
	Phone         string  `json:"phone"`
	Email         *string `json:"email,omitempty"`
	AddressLine1  string  `json:"addressLine1"`
	AddressLine2  *string `json:"addressLine2,omitempty"`
	City          string  `json:"city"`
	State         string  `json:"state"`
	Pincode       string  `json:"pincode"`
	SubtotalPaise int     `json:"subtotalPaise"`
	ShippingPaise int     `json:"shippingPaise"`
	// DiscountPaise is what a promo code took off the subtotal. Total is
	// subtotal - discount + shipping, and the database enforces it.
	DiscountPaise int          `json:"discountPaise"`
	PromoCode     *string      `json:"promoCode,omitempty"`
	TotalPaise    int          `json:"totalPaise"`
	Status        string       `json:"status"`
	PaymentStatus string       `json:"paymentStatus"`
	PaymentMethod string       `json:"paymentMethod"`
	Channel       string       `json:"channel"`
	CustomerNote  *string      `json:"customerNote,omitempty"`
	DispatchBy    *time.Time   `json:"dispatchBy,omitempty"`
	Items         []OrderItem  `json:"items"`
	Events        []OrderEvent `json:"events,omitempty"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     time.Time    `json:"updatedAt"`

	// The fields below are loaded only by the admin queries, so the public
	// tracking response leaves them out (zero values are omitted).
	PaymentRef *string `json:"paymentRef,omitempty"`
	AdminNote  *string `json:"adminNote,omitempty"`
	// Source is where the order came from: website, instagram, a tag the
	// owner typed. Not the checkout channel.
	Source string `json:"source,omitempty"`
	// ItemsDone and ItemsTotal drive the production checklist count.
	ItemsDone  *int `json:"itemsDone,omitempty"`
	ItemsTotal *int `json:"itemsTotal,omitempty"`
	// Payments are this order's PayU attempts, newest first. Admin only.
	Payments []PaymentAttempt `json:"payments,omitempty"`
	// RelatedOrder is the order this one is a return or replacement for.
	// LinkedOrders is the reverse: orders that point at this one.
	RelatedOrder *OrderLink  `json:"relatedOrder,omitempty"`
	LinkedOrders []OrderLink `json:"linkedOrders,omitempty"`

	// RelatedOrderID and RelationKind are the write side of RelatedOrder.
	RelatedOrderID *string `json:"-"`
	RelationKind   *string `json:"-"`

	// Promo is set by the service for the moment of creation only, so the
	// repository can redeem the code in the same transaction as the order.
	Promo *PromoApplied `json:"-"`
}

// OrderItem keeps snapshots of name, colour and price. A price change next
// month must not rewrite last month's invoice.
type OrderItem struct {
	ID                  string  `json:"id"`
	ProductID           *string `json:"productId,omitempty"`
	VariantID           *string `json:"variantId,omitempty"`
	ProductNameSnapshot string  `json:"productName"`
	ColourSnapshot      *string `json:"colour,omitempty"`
	MaterialSnapshot    *string `json:"material,omitempty"`
	UnitPricePaise      int     `json:"unitPricePaise"`
	Quantity            int     `json:"quantity"`
	LineTotalPaise      int     `json:"lineTotalPaise"`
	// IsDone is the production checklist tick: this line has been printed.
	IsDone bool `json:"isDone"`
}

// OrderLink is a short reference to another order, for the return and
// replacement links shown on both orders.
type OrderLink struct {
	ID          string `json:"id"`
	OrderNumber string `json:"orderNumber"`
	Kind        string `json:"kind"`
	Status      string `json:"status,omitempty"`
}

type OrderEvent struct {
	FromStatus *string   `json:"fromStatus,omitempty"`
	ToStatus   string    `json:"toStatus"`
	Note       *string   `json:"note,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// NewOrderLine is one requested line, before the server prices it.
type NewOrderLine struct {
	ProductID string
	VariantID string
	Quantity  int
}

// NewOrder is the validated checkout input. It deliberately carries no
// prices: every amount is recomputed server-side.
type NewOrder struct {
	Name         string
	Phone        string
	Email        string
	AddressLine1 string
	AddressLine2 string
	City         string
	State        string
	Pincode      string
	Note         string
	Channel      string
	// PaymentMethod is what the customer chose: "upi_manual" (the default, a
	// UPI transfer confirmed by hand) or "payu" (paid online, confirmed by
	// PayU). Anything else is refused.
	PaymentMethod  string
	Lines          []NewOrderLine
	IdempotencyKey string
	// PromoCode is whatever the customer typed; the service normalises it.
	PromoCode string
}
