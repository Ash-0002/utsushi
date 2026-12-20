package models

import "time"

// PromoCode mirrors promo_codes. Value is a whole percent for kind "percent"
// and paise for kind "flat".
type PromoCode struct {
	ID               string     `json:"id"`
	Code             string     `json:"code"`
	Description      *string    `json:"description,omitempty"`
	Kind             string     `json:"kind"`
	Value            int        `json:"value"`
	MaxDiscountPaise *int       `json:"maxDiscountPaise,omitempty"`
	MinSubtotalPaise int        `json:"minSubtotalPaise"`
	StartsAt         *time.Time `json:"startsAt,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	MaxUses          *int       `json:"maxUses,omitempty"`
	UsedCount        int        `json:"usedCount"`
	OnePerPhone      bool       `json:"onePerPhone"`
	IsActive         bool       `json:"isActive"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

// PromoInput is a create or patch. Nil means "leave as is" on update. The
// code itself is not editable: a typo is fixed by making a new code.
type PromoInput struct {
	Code             *string
	Description      *string
	Kind             *string
	Value            *int
	MaxDiscountPaise *int
	MinSubtotalPaise *int
	StartsAt         *time.Time
	ExpiresAt        *time.Time
	MaxUses          *int
	OnePerPhone      *bool
	IsActive         *bool
	// Clear names optional fields the owner emptied: "startsAt", "expiresAt",
	// "maxUses", "maxDiscountPaise". JSON null and "absent" differ in a PATCH.
	Clear map[string]bool
}

// PromoApplied is what an order records about the code it used. It is not
// serialised; the order's own promoCode and discountPaise carry it out.
type PromoApplied struct {
	ID            string
	Code          string
	OnePerPhone   bool
	DiscountPaise int
}

// InstagramPost mirrors instagram_posts.
type InstagramPost struct {
	ID        string    `json:"id"`
	ImageURL  string    `json:"imageUrl"`
	LinkURL   string    `json:"linkUrl"`
	Caption   *string   `json:"caption,omitempty"`
	Position  int       `json:"position"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// InstagramInput is a create or patch; nil leaves a field alone.
type InstagramInput struct {
	ImageURL *string
	LinkURL  *string
	Caption  *string
	Position *int
	IsActive *bool
}
