package models

import "time"

// PaymentAttempt is one trip to PayU for one order. An order can have several:
// a failed attempt followed by a successful retry is ordinary.
//
// It is admin-only. The public tracking response never loads it, and the
// transaction ids are no business of anyone but the owner reconciling against
// PayU's dashboard.
type PaymentAttempt struct {
	ID           string    `json:"id"`
	TxnID        string    `json:"txnid"`
	Status       string    `json:"status"` // pending, success or failure
	AmountPaise  int       `json:"amountPaise"`
	Mode         *string   `json:"mode,omitempty"`
	ProviderRef  *string   `json:"providerRef,omitempty"` // PayU's own id
	BankRef      *string   `json:"bankRef,omitempty"`     // for UPI, the RRN in the customer's app
	ErrorMessage *string   `json:"errorMessage,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
