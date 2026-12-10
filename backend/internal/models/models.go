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
