package models

import "time"

// Dashboard is the admin home screen. It is not a table: each field below is
// one query, and there is deliberately no per-row follow-up anywhere in it.
type Dashboard struct {
	OrdersByStatus       map[string]int `json:"ordersByStatus"`
	RevenueTodayPaise    int            `json:"revenueTodayPaise"`
	RevenueThisWeekPaise int            `json:"revenueThisWeekPaise"`
	NewQuoteCount        int            `json:"newQuoteCount"`
	OldestUnfulfilled    []QueuedOrder  `json:"oldestUnfulfilled"`
	LowAvailability      []LowStockItem `json:"lowAvailability"`
	// OrdersBySource counts the last 30 days of orders per source tag.
	OrdersBySource []SourceCount `json:"ordersBySource"`
}

// SourceCount is how many orders carry one source tag.
type SourceCount struct {
	Source string `json:"source"`
	Count  int    `json:"count"`
}

// QueuedOrder is the work-queue row: enough to decide what to print next,
// and nothing a shoulder-surfer should not see. No address, no email, and the
// phone is masked to its last four digits.
type QueuedOrder struct {
	ID            string    `json:"id"`
	OrderNumber   string    `json:"orderNumber"`
	CustomerName  string    `json:"customerName"`
	PhoneLast4    string    `json:"phoneLast4"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"paymentStatus"`
	TotalPaise    int       `json:"totalPaise"`
	ItemCount     int       `json:"itemCount"`
	CreatedAt     time.Time `json:"createdAt"`
}

// LowStockItem is a variant the owner has marked unavailable — "slate is out
// of filament" — so the dashboard can say which spool to reorder.
type LowStockItem struct {
	ProductID   string `json:"productId"`
	ProductName string `json:"productName"`
	ProductSlug string `json:"productSlug"`
	ColourName  string `json:"colourName"`
	ColourHex   string `json:"colourHex"`
}
