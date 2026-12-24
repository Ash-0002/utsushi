package service

// The owner's own order tools: orders entered by hand, the source tag, and
// the production checklist. They live apart from the queue and status code so
// that file stays the state machine and nothing else.
//
// An order entered here never sends the owner's alert email. That email is
// sent from OrderService.Create, which this file does not call: the owner is
// the one typing, and does not need telling.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

const (
	sourceMessage = "Use 1 to 30 letters, numbers, spaces or hyphens for the source."
	// maxManualPaise caps one amount typed by hand at Rs 1,00,000, which is
	// far above any real order and well below what could overflow a total.
	maxManualPaise = 10_000_000
)

var (
	sourcePattern = regexp.MustCompile(`^[a-z0-9 -]{1,30}$`)
	spaceRuns     = regexp.MustCompile(` {2,}`)
)

var relationKinds = map[string]bool{"return": true, "replacement": true, "issue": true}

// normaliseSource lowercases and trims a source tag and collapses runs of
// spaces, so "Instagram " and "instagram" are one tag. The second result is
// false when the tag cannot be stored.
func normaliseSource(raw string) (string, bool) {
	tag := spaceRuns.ReplaceAllString(strings.ToLower(strings.TrimSpace(raw)), " ")
	return tag, sourcePattern.MatchString(tag)
}

// Sources lists the source tags already in use, for the suggestions.
func (s *AdminOrderService) Sources(ctx context.Context) ([]models.SourceCount, error) {
	out, err := s.orders.Sources(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	return out, nil
}

// SetItemDone ticks one line of an order on or off the production checklist.
// It never moves the order's status: finishing the last line is the owner's
// cue to press "packed", not a reason for the system to press it.
func (s *AdminOrderService) SetItemDone(ctx context.Context, orderID, itemID string, done bool) (*models.Order, error) {
	order, err := s.orders.SetItemDone(ctx, orderID, itemID, done)
	switch {
	case errors.Is(err, repository.ErrOrderCancelled):
		return nil, fmt.Errorf("%w: this order is cancelled, so its items cannot be ticked off", ErrConflict)
	case errors.Is(err, repository.ErrItemNotFound):
		return nil, ErrNotFound
	case err != nil:
		return nil, fmt.Errorf("set item done: %w", err)
	case order == nil:
		return nil, ErrNotFound
	}
	return order, nil
}

// CreateManual saves an order the owner typed in: a message on Instagram, a
// neighbour, a replacement for a broken print.
//
// The same rule as checkout applies to money: the client sends no catalogue
// price. A catalogue line is priced here from the catalogue (or at zero when
// the owner marks it no-charge); only a custom line carries an amount, and
// that is the owner's own typing on an admin-only route.
func (s *AdminOrderService) CreateManual(ctx context.Context, in models.ManualOrder, by *string) (*models.Order, error) {
	fields := map[string]string{}

	cust := models.NewOrder{
		Name: in.Name, Phone: in.Phone, Email: in.Email,
		AddressLine1: in.AddressLine1, City: in.City, State: in.State, Pincode: in.Pincode,
	}
	validateCustomer(&cust, fields)

	source, ok := normaliseSource(in.Source)
	if !ok {
		fields["source"] = sourceMessage
	}

	if in.ShippingPaise < 0 || in.ShippingPaise > maxManualPaise {
		fields["shippingPaise"] = "Enter shipping as zero or more rupees."
	}

	in.PaymentStatus = strings.TrimSpace(in.PaymentStatus)
	in.PaymentRef = strings.TrimSpace(in.PaymentRef)
	if in.PaymentStatus == "" {
		in.PaymentStatus = "pending"
	}
	if in.PaymentStatus != "pending" && in.PaymentStatus != "paid" {
		fields["paymentStatus"] = "Payment status must be pending or paid."
	} else {
		checkPayment(in.PaymentStatus, in.PaymentRef, fields)
	}

	if !validator.InRange(in.AdminNote, 0, 2000) {
		fields["adminNote"] = "Keep the note under 2000 characters."
	}
	if !validator.InRange(in.CustomerNote, 0, 500) {
		fields["customerNote"] = "Keep the customer note under 500 characters."
	}

	// A return or replacement names the order it is about, or says nothing.
	in.RelatedOrderID = strings.TrimSpace(in.RelatedOrderID)
	in.RelationKind = strings.TrimSpace(in.RelationKind)
	switch {
	case in.RelatedOrderID == "" && in.RelationKind == "":
	case in.RelatedOrderID == "":
		fields["relatedOrderId"] = "Choose the order this one is linked to."
	case in.RelationKind == "" || !relationKinds[in.RelationKind]:
		fields["relationKind"] = "Choose return, replacement or issue."
	case !validator.IsUUID(in.RelatedOrderID):
		fields["relatedOrderId"] = "We could not find that order."
	default:
		exists, err := s.orders.OrderExists(ctx, in.RelatedOrderID)
		if err != nil {
			return nil, fmt.Errorf("check related order: %w", err)
		}
		if !exists {
			fields["relatedOrderId"] = "We could not find that order."
		}
	}

	items, err := s.priceManualLines(ctx, in.Lines, fields)
	if err != nil {
		return nil, err
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	subtotal := 0
	for _, it := range items {
		subtotal += it.LineTotalPaise
	}

	order := &models.Order{
		CustomerName:  cust.Name,
		Phone:         cust.Phone,
		Email:         optional(cust.Email),
		AddressLine1:  cust.AddressLine1,
		AddressLine2:  optional(in.AddressLine2),
		City:          cust.City,
		State:         cust.State,
		Pincode:       cust.Pincode,
		SubtotalPaise: subtotal,
		ShippingPaise: in.ShippingPaise,
		TotalPaise:    subtotal + in.ShippingPaise,
		PaymentMethod: "upi_manual",
		PaymentStatus: in.PaymentStatus,
		PaymentRef:    optional(in.PaymentRef),
		Channel:       "whatsapp",
		CustomerNote:  optional(in.CustomerNote),
		AdminNote:     optional(in.AdminNote),
		Source:        source,
		Items:         items,
	}
	if in.RelatedOrderID != "" {
		order.RelatedOrderID = &in.RelatedOrderID
		order.RelationKind = &in.RelationKind
	}

	note := fmt.Sprintf("Order added by hand (source: %s).", source)
	if in.PaymentStatus == "paid" {
		note += fmt.Sprintf(" Payment marked paid (ref %s).", in.PaymentRef)
	}

	if err := s.orders.CreateManual(ctx, order, note, by); err != nil {
		if errors.Is(err, repository.ErrRelatedOrderMissing) {
			return nil, NewFieldError(map[string]string{"relatedOrderId": "We could not find that order."})
		}
		return nil, fmt.Errorf("create manual order: %w", err)
	}
	return s.Get(ctx, order.ID)
}

// priceManualLines turns the requested lines into order items. Problems are
// added to fields, keyed items.N.field like checkout.
func (s *AdminOrderService) priceManualLines(ctx context.Context, lines []models.ManualOrderLine,
	fields map[string]string) ([]models.OrderItem, error) {

	switch {
	case len(lines) == 0:
		fields["items"] = "Add at least one item."
		return nil, nil
	case len(lines) > maxOrderLines:
		fields["items"] = fmt.Sprintf("An order can hold at most %d different items.", maxOrderLines)
		return nil, nil
	}

	var ids []string
	seen := map[string]bool{}
	for i, l := range lines {
		key := func(f string) string { return fmt.Sprintf("items.%d.%s", i, f) }
		if l.Quantity < 1 || l.Quantity > maxLineQuantity {
			fields[key("quantity")] = fmt.Sprintf("Quantity must be between 1 and %d.", maxLineQuantity)
		}
		id := strings.TrimSpace(l.ProductID)
		if id == "" {
			continue
		}
		if !validator.IsUUID(id) {
			fields[key("productId")] = "This product is not in the catalogue."
			continue
		}
		if l.UnitPricePaise != 0 {
			fields[key("unitPricePaise")] = "A catalogue item is priced by the catalogue. Add a custom item to set a price."
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	byID := map[string]models.Product{}
	if len(ids) > 0 {
		found, _, err := s.products.List(ctx, models.ProductFilter{
			IDs: ids, Page: 1, Limit: maxOrderLines * 2, Sort: "newest",
		})
		if err != nil {
			return nil, fmt.Errorf("load products: %w", err)
		}
		for _, p := range found {
			byID[p.ID] = p
		}
	}

	items := make([]models.OrderItem, 0, len(lines))
	for i, l := range lines {
		key := func(f string) string { return fmt.Sprintf("items.%d.%s", i, f) }
		if _, bad := fields[key("quantity")]; bad {
			continue
		}

		productID := strings.TrimSpace(l.ProductID)
		if productID == "" {
			name := strings.TrimSpace(l.Name)
			switch {
			case !validator.InRange(name, 1, 120):
				fields[key("name")] = "Enter what this item is."
			case l.UnitPricePaise < 0 || l.UnitPricePaise > maxManualPaise:
				fields[key("unitPricePaise")] = "Enter a price of zero or more rupees."
			default:
				items = append(items, models.OrderItem{
					ProductNameSnapshot: name,
					UnitPricePaise:      l.UnitPricePaise,
					Quantity:            l.Quantity,
					LineTotalPaise:      l.UnitPricePaise * l.Quantity,
				})
			}
			continue
		}
		if _, bad := fields[key("productId")]; bad {
			continue
		}

		product, ok := byID[productID]
		if !ok {
			fields[key("productId")] = "This product is not in the catalogue."
			continue
		}
		item := models.OrderItem{
			ProductID:           strPtr(product.ID),
			ProductNameSnapshot: product.Name,
			MaterialSnapshot:    strPtr(product.Material),
			Quantity:            l.Quantity,
		}
		unit := product.PricePaise
		if variantID := strings.TrimSpace(l.VariantID); variantID != "" {
			variant, ok := findVariant(product, variantID)
			if !ok {
				fields[key("variantId")] = "That colour is not available for this product."
				continue
			}
			item.VariantID = strPtr(variant.ID)
			item.ColourSnapshot = strPtr(variant.ColourName)
			unit += variant.PriceDeltaPaise
		}
		if unit < 0 || l.NoCharge {
			unit = 0
		}
		item.UnitPricePaise = unit
		item.LineTotalPaise = unit * l.Quantity
		items = append(items, item)
	}
	return items, nil
}
