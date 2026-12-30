package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

const (
	maxOrderLines    = 20
	maxLineQuantity  = 50
	fallbackShipping = 6000 // paise
	// shopTimezone is the shop's wall clock: Noida, Uttar Pradesh.
	shopTimezone     = "Asia/Kolkata"
	fallbackFreeOver = 150000 // paise
	fallbackDispatch = 5      // days
)

type OrderService struct {
	orders   *repository.OrderRepo
	products *repository.ProductRepo
	settings *repository.SettingsRepo
	// promos checks promo codes. Nil means the shop takes no codes, which is
	// how the alert-only tests build the service.
	promos *PromoService
	// whatsAppFallback is used when the settings row is empty.
	whatsAppFallback string
	// alerts emails the owner when an order is placed. Nil, or configured
	// without an API key, means the feature is off and checkout is unchanged.
	alerts notify.Sender
	// adminBaseURL is where the alert's "open this order" link points.
	adminBaseURL string
	// onlinePayments is true when PayU is configured. Without it an order can
	// only be placed for the manual UPI flow.
	onlinePayments bool
	log            *slog.Logger
}

// SetOnlinePayments tells the service whether PayU is available. A setter
// rather than a constructor argument keeps every existing caller unchanged:
// the default, and the state of every test that predates PayU, is "off".
func (s *OrderService) SetOnlinePayments(on bool) { s.onlinePayments = on }

// Payment methods a customer can choose at checkout.
const (
	PaymentManualUPI = "upi_manual"
	PaymentPayU      = "payu"

	// PayU rejects an email longer than this, so it is refused up front
	// rather than after the customer has been sent to PayU.
	maxPayUEmail = 50
)

func NewOrderService(o *repository.OrderRepo, p *repository.ProductRepo,
	s *repository.SettingsRepo, promos *PromoService, whatsApp string,
	alerts notify.Sender, adminBaseURL string, log *slog.Logger) *OrderService {
	return &OrderService{
		orders:           o,
		products:         p,
		settings:         s,
		promos:           promos,
		whatsAppFallback: whatsApp,
		alerts:           alerts,
		adminBaseURL:     adminBaseURL,
		log:              log,
	}
}

// CreatedOrder is what the checkout screen needs back.
type CreatedOrder struct {
	Order       *models.Order
	WhatsAppURL string
	// UPIURI is the `upi://pay?...` deep link for the manual transfer that
	// is the whole of phase 1 payment. Empty when no VPA is configured, the
	// same way WhatsAppURL is empty without a shop number.
	UPIURI string
}

// Create prices and persists an order.
//
// The client sends product ids, variant ids and quantities. It does NOT send
// prices, and any price it did send would be ignored: every amount below is
// read from the database and recomputed here. This is the single most
// security-sensitive function in the codebase.
func (s *OrderService) Create(ctx context.Context, in models.NewOrder) (*CreatedOrder, error) {
	if err := validateNewOrder(&in); err != nil {
		return nil, err
	}
	if err := s.validatePaymentChoice(&in); err != nil {
		return nil, err
	}

	// A repeat submission returns the original order rather than a second one.
	if in.IdempotencyKey != "" {
		existing, err := s.orders.FindByIdempotencyKey(ctx, in.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("idempotency lookup: %w", err)
		}
		if existing != nil {
			return s.decorate(ctx, existing)
		}
	}

	settings, err := s.settings.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if !repository.BoolSetting(settings, "accepting_orders", true) {
		return nil, fmt.Errorf("%w: the shop is not accepting orders right now", ErrOrdersClosed)
	}

	// Load only the products actually referenced, and only live ones.
	ids := make([]string, 0, len(in.Lines))
	seen := map[string]bool{}
	for _, l := range in.Lines {
		if !seen[l.ProductID] {
			seen[l.ProductID] = true
			ids = append(ids, l.ProductID)
		}
	}

	found, _, err := s.products.List(ctx, models.ProductFilter{
		IDs: ids, Page: 1, Limit: maxOrderLines * 2, Sort: "newest",
	})
	if err != nil {
		return nil, fmt.Errorf("load products: %w", err)
	}

	byID := make(map[string]models.Product, len(found))
	for _, p := range found {
		byID[p.ID] = p
	}

	order := &models.Order{
		CustomerName:  in.Name,
		Phone:         in.Phone,
		AddressLine1:  in.AddressLine1,
		City:          in.City,
		State:         in.State,
		Pincode:       in.Pincode,
		PaymentMethod: in.PaymentMethod,
		Channel:       in.Channel,
		Items:         make([]models.OrderItem, 0, len(in.Lines)),
	}
	order.Email = optional(in.Email)
	order.AddressLine2 = optional(in.AddressLine2)
	order.CustomerNote = optional(in.Note)

	fields := map[string]string{}
	subtotal := 0
	longestLead := 0

	for i, line := range in.Lines {
		product, ok := byID[line.ProductID]
		if !ok {
			fields[fmt.Sprintf("items.%d.productId", i)] =
				"This product is no longer available."
			continue
		}

		variant, ok := findVariant(product, line.VariantID)
		if !ok {
			fields[fmt.Sprintf("items.%d.variantId", i)] =
				"That colour is not available for this product."
			continue
		}
		if !variant.IsAvailable {
			fields[fmt.Sprintf("items.%d.variantId", i)] =
				fmt.Sprintf("%s is out of filament at the moment.", variant.ColourName)
			continue
		}

		// The only place a unit price is ever produced.
		unit := product.PricePaise + variant.PriceDeltaPaise
		if unit < 0 {
			unit = 0
		}
		lineTotal := unit * line.Quantity
		subtotal += lineTotal

		if product.LeadTimeDays > longestLead {
			longestLead = product.LeadTimeDays
		}

		colour := variant.ColourName
		material := product.Material
		order.Items = append(order.Items, models.OrderItem{
			ProductID:           strPtr(product.ID),
			VariantID:           strPtr(variant.ID),
			ProductNameSnapshot: product.Name,
			ColourSnapshot:      &colour,
			MaterialSnapshot:    &material,
			UnitPricePaise:      unit,
			Quantity:            line.Quantity,
			LineTotalPaise:      lineTotal,
		})
	}

	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	// The promo is judged against the subtotal this function just computed
	// from catalogue prices. Nothing the browser says about money is read.
	discount := 0
	if code := NormalisePromoCode(in.PromoCode); code != "" {
		if s.promos == nil {
			return nil, NewFieldError(map[string]string{"promoCode": "That code isn't valid."})
		}
		outcome, err := s.promos.Evaluate(ctx, code, subtotal, in.Phone, time.Now())
		if err != nil {
			return nil, err
		}
		discount = outcome.Applied.DiscountPaise
		order.Promo = &outcome.Applied
		order.PromoCode = &outcome.Applied.Code
	}

	flat := repository.IntSetting(settings, "flat_shipping_paise", fallbackShipping)
	freeOver := repository.IntSetting(settings, "free_shipping_threshold_paise", fallbackFreeOver)

	// Free shipping is earned by what the customer actually pays for the
	// goods, so it is judged after the discount. A code cannot be stacked on
	// top of free shipping that the discounted basket no longer qualifies for.
	shipping := flat
	if freeOver > 0 && subtotal-discount >= freeOver {
		shipping = 0
	}

	order.SubtotalPaise = subtotal
	order.DiscountPaise = discount
	order.ShippingPaise = shipping
	order.TotalPaise = subtotal - discount + shipping

	if longestLead == 0 {
		longestLead = repository.IntSetting(settings, "dispatch_days_max", fallbackDispatch)
	}
	/*
	 * Counted from the shop's calendar day, not the server's.
	 *
	 * dispatch_by is a DATE, and this used to be time.Now() in whatever zone
	 * the process happened to run in. Hosted in UTC that is wrong for five
	 * and a half hours out of every twenty-four: between 00:00 and 05:30 IST
	 * it is still yesterday in UTC, so every order placed overnight -- when a
	 * good share of Instagram orders arrive -- promised dispatch a day
	 * earlier than intended, and the shop would miss a date it never meant to
	 * give.
	 *
	 * Asia/Kolkata is already this codebase's definition of the shop's wall
	 * clock; dashboard_repo.go fixes the same zone so that "today's revenue"
	 * means today in Noida. This makes the promise agree with it.
	 *
	 * If the zone database is unavailable the server's own clock is used
	 * rather than failing the order: a date that may be a day early still
	 * beats refusing to take the money.
	 */
	now := time.Now()
	if shopZone, err := time.LoadLocation(shopTimezone); err == nil {
		now = now.In(shopZone)
	}
	dispatch := now.AddDate(0, 0, longestLead)
	order.DispatchBy = &dispatch

	if err := s.orders.Create(ctx, order, in.IdempotencyKey); err != nil {
		// Two identical submissions can race past the lookup above; the unique
		// index settles it and we return the winner.
		if errors.Is(err, repository.ErrDuplicateIdempotencyKey) {
			existing, lookupErr := s.orders.FindByIdempotencyKey(ctx, in.IdempotencyKey)
			if lookupErr == nil && existing != nil {
				return s.decorate(ctx, existing)
			}
		}
		// The code was valid a moment ago and is not any more: someone else
		// took the last use, or this number used it in a parallel request.
		// Nothing was written, so the customer can simply carry on.
		if errors.Is(err, repository.ErrPromoExhausted) {
			return nil, NewFieldError(map[string]string{"promoCode": "That code was just fully claimed."})
		}
		if errors.Is(err, repository.ErrPromoPhoneUsed) {
			return nil, NewFieldError(map[string]string{"promoCode": "This phone number has already used that code."})
		}
		return nil, fmt.Errorf("create order: %w", err)
	}

	// The row is committed. Only now, and only for an order that is genuinely
	// new -- a repeat submission returns above, so the owner is not emailed
	// twice about one order. This hands off to a goroutine and returns at
	// once; see notifyOrderPlaced for why it cannot touch this request.
	//
	// An online order is the exception. It exists the moment the customer
	// reaches checkout but is not an order until PayU says the money has
	// arrived, and most of them (an abandoned PayU page, a declined card)
	// never will. The owner is told when it is paid instead.
	if order.PaymentMethod != PaymentPayU {
		s.notifyOrderPlaced(ctx, order)
	}

	return s.decorate(ctx, order)
}

// validatePaymentChoice settles which way the customer is paying and refuses
// a choice the shop cannot honour. The empty value means the manual UPI flow,
// which is what every client that predates PayU sends.
func (s *OrderService) validatePaymentChoice(in *models.NewOrder) error {
	switch strings.TrimSpace(in.PaymentMethod) {
	case "", PaymentManualUPI:
		in.PaymentMethod = PaymentManualUPI
		return nil
	case PaymentPayU:
		in.PaymentMethod = PaymentPayU
	default:
		return NewFieldError(map[string]string{"paymentMethod": "Choose how you would like to pay."})
	}

	if !s.onlinePayments {
		return NewFieldError(map[string]string{
			"paymentMethod": "Online payment is not available right now. Please order on WhatsApp instead.",
		})
	}
	// PayU sends the receipt to this address and will not accept a payment
	// without one, so it is required here and not after the fact.
	email := strings.TrimSpace(in.Email)
	switch {
	case email == "":
		return NewFieldError(map[string]string{"email": "Enter your email to pay online."})
	case len(email) > maxPayUEmail:
		return NewFieldError(map[string]string{
			"email": fmt.Sprintf("Use an email of %d characters or fewer to pay online.", maxPayUEmail),
		})
	}
	return nil
}

// Track returns an order for the public tracking page. The phone number must
// match: without it we report not-found rather than unauthorised, so the
// endpoint never confirms that an order number exists.
func (s *OrderService) Track(ctx context.Context, number, phone string) (*models.Order, error) {
	normalised := validator.NormalisePhone(phone)
	if normalised == "" {
		return nil, ErrNotFound
	}

	order, err := s.orders.FindByNumber(ctx, strings.ToUpper(strings.TrimSpace(number)))
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	if order == nil || order.Phone != normalised {
		return nil, ErrNotFound
	}

	// Tracking is public, so strip everything the customer does not need to
	// see and an onlooker should not.
	order.AddressLine1 = ""
	order.AddressLine2 = nil
	order.Email = nil
	return order, nil
}

func (s *OrderService) decorate(ctx context.Context, o *models.Order) (*CreatedOrder, error) {
	number := s.whatsAppFallback
	var vpa, payee string

	// One settings read serves both links. A failure here costs the customer
	// the deep links, not the order they have already placed.
	if settings, err := s.settings.All(ctx); err == nil {
		if v := strings.TrimSpace(settings["whatsapp_number"]); v != "" {
			number = v
		}
		vpa = strings.TrimSpace(settings["upi_vpa"])
		payee = strings.TrimSpace(settings["upi_payee_name"])
	}

	return &CreatedOrder{
		Order:       o,
		WhatsAppURL: buildWhatsAppURL(number, o),
		UPIURI:      BuildUPIURI(vpa, payee, o.OrderNumber, o.TotalPaise),
	}, nil
}

// buildWhatsAppURL pre-fills the message the customer sends. An empty shop
// number yields an empty string, and the frontend falls back to showing the
// order number instead of a broken link.
func buildWhatsAppURL(shopNumber string, o *models.Order) string {
	digits := validator.NormalisePhone(shopNumber)
	if digits == "" {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Order %s\n\n", o.OrderNumber)
	for _, it := range o.Items {
		colour := ""
		if it.ColourSnapshot != nil {
			colour = " (" + *it.ColourSnapshot + ")"
		}
		fmt.Fprintf(&b, "%d x %s%s - %s\n",
			it.Quantity, it.ProductNameSnapshot, colour, rupees(it.LineTotalPaise))
	}
	fmt.Fprintf(&b, "\nSubtotal: %s\n%sShipping: %s\nTotal: %s\n\n",
		rupees(o.SubtotalPaise), discountLine(o), rupees(o.ShippingPaise), rupees(o.TotalPaise))
	fmt.Fprintf(&b, "%s\n%s, %s %s\nPhone: %s\n",
		o.AddressLine1, o.City, o.State, o.Pincode, o.Phone)

	// wa.me expects the country code without a plus.
	if len(digits) == 10 {
		digits = "91" + digits
	}
	return "https://wa.me/" + digits + "?text=" + url.QueryEscape(b.String())
}

// discountLine is the "Discount (CODE): -Rs 200" line, or nothing when no
// code was used. Shared by the WhatsApp text and the owner's alert email.
func discountLine(o *models.Order) string {
	if o.DiscountPaise <= 0 {
		return ""
	}
	label := "Discount"
	if o.PromoCode != nil && *o.PromoCode != "" {
		label += " (" + *o.PromoCode + ")"
	}
	return fmt.Sprintf("%s: -%s\n", label, rupees(o.DiscountPaise))
}

// rupees formats paise for the WhatsApp message. Integer maths only.
func rupees(paise int) string {
	if paise%100 == 0 {
		return fmt.Sprintf("Rs %d", paise/100)
	}
	return fmt.Sprintf("Rs %d.%02d", paise/100, paise%100)
}

func validateNewOrder(in *models.NewOrder) error {
	fields := map[string]string{}
	validateCustomer(in, fields)

	switch in.Channel {
	case "":
		in.Channel = "whatsapp"
	case "whatsapp", "web":
	default:
		fields["channel"] = "Unknown checkout channel."
	}

	switch {
	case len(in.Lines) == 0:
		fields["items"] = "Your cart is empty."
	case len(in.Lines) > maxOrderLines:
		fields["items"] = fmt.Sprintf("An order can hold at most %d different items.", maxOrderLines)
	}

	for i, l := range in.Lines {
		// The product id is looked up with `products.id = ANY($1)`, so a
		// malformed one is not a miss: Postgres refuses the parameter and the
		// whole checkout fails with a 500. The message is the same one an
		// id that no longer exists gets, because to the customer holding a
		// stale cart the two are the same situation.
		switch {
		case strings.TrimSpace(l.ProductID) == "":
			fields[fmt.Sprintf("items.%d.productId", i)] = "Missing product."
		case !validator.IsUUID(strings.TrimSpace(l.ProductID)):
			fields[fmt.Sprintf("items.%d.productId", i)] =
				"This product is no longer available."
		}
		if strings.TrimSpace(l.VariantID) == "" {
			fields[fmt.Sprintf("items.%d.variantId", i)] = "Choose a colour."
		}
		if l.Quantity < 1 || l.Quantity > maxLineQuantity {
			fields[fmt.Sprintf("items.%d.quantity", i)] =
				fmt.Sprintf("Quantity must be between 1 and %d.", maxLineQuantity)
		}
	}

	if len(fields) > 0 {
		return NewFieldError(fields)
	}
	return nil
}

// validateCustomer checks and tidies the customer and address fields, which
// are the same for a checkout and for an order the owner enters by hand.
func validateCustomer(in *models.NewOrder, fields map[string]string) {
	in.Name = strings.TrimSpace(in.Name)
	if !validator.InRange(in.Name, 2, 80) {
		fields["name"] = "Enter your full name."
	}

	in.Phone = validator.NormalisePhone(in.Phone)
	if !validator.IsPhone(in.Phone) {
		fields["phone"] = "Enter a 10-digit mobile number we can reach on WhatsApp."
	}

	in.AddressLine1 = strings.TrimSpace(in.AddressLine1)
	if !validator.InRange(in.AddressLine1, 5, 160) {
		fields["addressLine1"] = "Enter the street address."
	}

	in.City = strings.TrimSpace(in.City)
	if !validator.InRange(in.City, 2, 60) {
		fields["city"] = "Enter the city."
	}

	in.State = strings.TrimSpace(in.State)
	if !validator.InRange(in.State, 2, 60) {
		fields["state"] = "Enter the state."
	}

	in.Pincode = strings.TrimSpace(in.Pincode)
	if !validator.IsPincode(in.Pincode) {
		fields["pincode"] = "Enter a 6-digit pincode."
	}

	if in.Email = strings.TrimSpace(in.Email); in.Email != "" {
		if !strings.Contains(in.Email, "@") || !validator.InRange(in.Email, 5, 120) {
			fields["email"] = "That email address does not look right."
		}
	}
}

func findVariant(p models.Product, variantID string) (models.Variant, bool) {
	for _, v := range p.Variants {
		if v.ID == variantID {
			return v, true
		}
	}
	return models.Variant{}, false
}

func strPtr(s string) *string { return &s }

func optional(s string) *string {
	if t := strings.TrimSpace(s); t != "" {
		return &t
	}
	return nil
}
