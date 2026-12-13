package models

import "time"

// Quote mirrors quote_requests: the custom-print funnel. The model file itself
// lives in R2; only its key and metadata are stored here.
type Quote struct {
	ID                 string     `json:"id"`
	Reference          string     `json:"reference"`
	Name               string     `json:"name"`
	Phone              string     `json:"phone"`
	Email              *string    `json:"email,omitempty"`
	Description        string     `json:"description"`
	Material           string     `json:"material"`
	ColourName         *string    `json:"colourName,omitempty"`
	Finish             string     `json:"finish"`
	Quantity           int        `json:"quantity"`
	NeededBy           *time.Time `json:"neededBy,omitempty"`
	FileURL            *string    `json:"fileUrl,omitempty"`
	FileName           *string    `json:"fileName,omitempty"`
	FileSizeBytes      *int64     `json:"fileSizeBytes,omitempty"`
	ReferenceImageURLs []string   `json:"referenceImageUrls"`
	// ReferenceImageCount lets the list say "3 photos" without sending keys.
	ReferenceImageCount int       `json:"referenceImageCount"`
	Status              string    `json:"status"`
	QuotedPricePaise    *int      `json:"quotedPricePaise,omitempty"`
	AdminNote           *string   `json:"adminNote,omitempty"`
	CreatedAt           time.Time `json:"createdAt"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

// NewQuote is the validated public input. The customer never supplies a
// status, a reference or a price.
type NewQuote struct {
	Name          string
	Phone         string
	Email         string
	Description   string
	Material      string
	ColourName    string
	Finish        string
	Quantity      int
	NeededBy      string
	FileKey       string
	FileName      string
	FileSizeBytes int64
	// ReferenceKeys are customer photo keys, at most four.
	ReferenceKeys []string
}

// QuoteFilter is the parsed admin list query.
type QuoteFilter struct {
	Status string
	Page   int
	Limit  int
}

func (f QuoteFilter) Offset() int { return (f.Page - 1) * f.Limit }

// QuotePatch is the admin edit. A nil field is "leave alone", which is what
// makes PATCH partial without a second request shape.
type QuotePatch struct {
	Status           *string
	QuotedPricePaise *int
	AdminNote        *string
}
