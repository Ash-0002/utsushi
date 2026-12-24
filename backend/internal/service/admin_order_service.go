package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

const (
	adminPageLimit   = 20
	maxAdminPageSize = 100
)

// orderTransitions is the state machine drawn in ARCHITECTURE.md §6, written
// out once. A status is a promise to the customer, so the moves are listed
// explicitly rather than inferred: "printing" back to "queued" is a reprint
// after a failed plate, and "shipped" to "cancelled" is a lost parcel. There
// is no path out of delivered or cancelled, and none out of queued or packed
// to cancelled either -- the diagram does not draw one, and widening a state
// machine by guesswork is how audit trails stop matching reality.
var orderTransitions = map[string][]string{
	"received":  {"queued", "cancelled"},
	"queued":    {"printing"},
	"printing":  {"packed", "queued"},
	"packed":    {"shipped"},
	"shipped":   {"delivered", "cancelled"},
	"delivered": {},
	"cancelled": {},
}

var orderStatuses = func() map[string]bool {
	out := make(map[string]bool, len(orderTransitions))
	for status := range orderTransitions {
		out[status] = true
	}
	return out
}()

var paymentStatuses = map[string]bool{
	"pending": true, "paid": true, "refunded": true, "failed": true,
}

// CanTransition reports whether the state machine permits a move. Exported
// because the repository is handed it as a predicate, which is how the check
// and the write end up inside one transaction.
func CanTransition(from, to string) bool {
	if from == to {
		return false
	}
	for _, allowed := range orderTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

// AllowedTransitions is what the admin screen renders as buttons, so an
// illegal move is not offered in the first place.
//
// It returns a copy. Handing the caller orderTransitions' own slice makes the
// state machine writable from anywhere in the process: one assignment or
// append to the returned value rewrites what every later order is allowed to
// do, and nothing in the audit log would say why. The map is package-level
// and shared by every request, so the copy is the only thing keeping it
// immutable.
func AllowedTransitions(from string) []string {
	allowed := orderTransitions[from]
	// make, not append to a nil slice: a status with no moves out of it must
	// give an empty slice rather than a nil, because the admin screen renders
	// these and a nil would be a JSON null instead of an empty row of
	// controls.
	out := make([]string, len(allowed))
	copy(out, allowed)
	return out
}

type AdminOrderService struct {
	orders *repository.OrderRepo
	// products prices the catalogue lines of an order entered by hand.
	products *repository.ProductRepo
}

func NewAdminOrderService(o *repository.OrderRepo, p *repository.ProductRepo) *AdminOrderService {
	return &AdminOrderService{orders: o, products: p}
}

// OrderList carries the page meta beside the rows.
type OrderList struct {
	Orders []models.Order
	Total  int
	Page   int
	Limit  int
}

// List is the work queue. The default sort is decided in the repository
// (oldest unfulfilled first) because it is a property of the screen, not of
// the request.
func (s *AdminOrderService) List(ctx context.Context, f models.OrderFilter) (*OrderList, error) {
	fields := map[string]string{}

	f.Status = strings.TrimSpace(f.Status)
	if f.Status != "" && !orderStatuses[f.Status] {
		fields["status"] = "Unknown order status."
	}
	f.PaymentStatus = strings.TrimSpace(f.PaymentStatus)
	if f.PaymentStatus != "" && !paymentStatuses[f.PaymentStatus] {
		fields["paymentStatus"] = "Unknown payment status."
	}
	if f.Source = strings.TrimSpace(f.Source); f.Source != "" {
		var ok bool
		if f.Source, ok = normaliseSource(f.Source); !ok {
			fields["source"] = sourceMessage
		}
	}

	// A search that holds no letters is treated as a phone number and
	// normalised the same way the stored number was, so "+91 98765 43210"
	// finds the order it placed. An order number contains letters
	// ("UTS-00041"), so it is passed through untouched and matched by the
	// ILIKE in the repository.
	f.Query = strings.TrimSpace(f.Query)
	if !hasLetter(f.Query) {
		if digits := validator.NormalisePhone(f.Query); len(digits) >= 4 {
			f.Query = digits
		}
	}
	if len(f.Query) > 80 {
		fields["q"] = "That search is too long."
	}

	if f.Page < 1 {
		f.Page = 1
	}
	switch {
	case f.Limit == 0:
		f.Limit = adminPageLimit
	case f.Limit < 1 || f.Limit > maxAdminPageSize:
		fields["limit"] = fmt.Sprintf("Limit must be between 1 and %d.", maxAdminPageSize)
	}

	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	orders, total, err := s.orders.AdminList(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return &OrderList{Orders: orders, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *AdminOrderService) Get(ctx context.Context, id string) (*models.Order, error) {
	order, err := s.orders.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	if order == nil {
		return nil, ErrNotFound
	}
	return order, nil
}

// SetStatus moves an order through the state machine and records the move.
// An illegal move is ErrConflict, which the handler renders as
// 409 INVALID_TRANSITION.
func (s *AdminOrderService) SetStatus(ctx context.Context, id, to, note string, by *string) (*models.Order, error) {
	to = strings.TrimSpace(to)
	if !orderStatuses[to] {
		return nil, NewFieldError(map[string]string{
			"to": "Unknown order status.",
		})
	}
	if !validator.InRange(note, 0, 500) {
		return nil, NewFieldError(map[string]string{
			"note": "Keep the note under 500 characters.",
		})
	}

	order, err := s.orders.UpdateStatus(ctx, id, to, optional(note), by, CanTransition)
	switch {
	case errors.Is(err, repository.ErrTransitionRejected):
		return nil, fmt.Errorf("%w: that status change is not allowed", ErrConflict)
	case err != nil:
		return nil, fmt.Errorf("update status: %w", err)
	case order == nil:
		return nil, ErrNotFound
	}
	return order, nil
}

// SetPayment is how a manual UPI transfer is marked paid.
//
// PAYMENTS.md carries the rule that matters and it is not enforceable in
// code: the owner confirms the transfer in the banking app, never from a
// screenshot the customer sent. All this function can do is record what the
// owner decided, and who decided it.
func (s *AdminOrderService) SetPayment(ctx context.Context, id, paymentStatus, paymentRef string, by *string) (*models.Order, error) {
	paymentStatus = strings.TrimSpace(paymentStatus)
	paymentRef = strings.TrimSpace(paymentRef)

	fields := map[string]string{}
	checkPayment(paymentStatus, paymentRef, fields)
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	note := "Payment marked " + paymentStatus + "."
	if paymentRef != "" {
		note = fmt.Sprintf("Payment marked %s (ref %s).", paymentStatus, paymentRef)
	}

	order, err := s.orders.UpdatePayment(ctx, id, paymentStatus, optional(paymentRef), note, by)
	if err != nil {
		return nil, fmt.Errorf("update payment: %w", err)
	}
	if order == nil {
		return nil, ErrNotFound
	}
	return order, nil
}

// checkPayment is the rule for recording money: a known status, a short
// reference, and a reference for anything marked paid. The mark-paid endpoint
// and an order entered by hand both go through it, so there is one rule.
func checkPayment(paymentStatus, paymentRef string, fields map[string]string) {
	if !paymentStatuses[paymentStatus] {
		fields["paymentStatus"] = "Payment status must be pending, paid, refunded or failed."
	}
	if !validator.InRange(paymentRef, 0, 120) {
		fields["paymentRef"] = "Keep the reference under 120 characters."
	}
	if paymentStatus == "paid" && paymentRef == "" {
		fields["paymentRef"] = "Enter the UPI reference from the bank app."
	}
}

// SetAdminNote stores the internal note shown only in the admin.
func (s *AdminOrderService) SetAdminNote(ctx context.Context, id, note string) (*models.Order, error) {
	if !validator.InRange(note, 0, 2000) {
		return nil, NewFieldError(map[string]string{
			"note": "Keep the note under 2000 characters.",
		})
	}
	order, err := s.orders.UpdateAdminNote(ctx, id, optional(note))
	if err != nil {
		return nil, fmt.Errorf("update note: %w", err)
	}
	if order == nil {
		return nil, ErrNotFound
	}
	return order, nil
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
