package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

// settingKind says how a value is validated and nothing more. Every setting
// is stored as TEXT; this is the shape the application expects to read back.
type settingKind int

const (
	kindText settingKind = iota
	kindInt
	kindBool
	kindPhone
	kindVPA
)

type settingSpec struct {
	kind   settingKind
	maxLen int
	minInt int
	// allowEmpty lets an int setting stay blank, meaning "not set yet".
	allowEmpty bool
	message    string
}

// settingSpecs is the whole settings vocabulary. A key that is not in this
// map does not exist: PUT /admin/settings answers 422 for it, so a typo
// cannot create a dead row that nothing ever reads.
var settingSpecs = map[string]settingSpec{
	"whatsapp_number":               {kind: kindPhone, message: "Enter a 10-digit mobile number."},
	"upi_vpa":                       {kind: kindVPA, message: "Enter a UPI ID such as utsushi@okhdfcbank."},
	"upi_payee_name":                {kind: kindText, maxLen: 80},
	"flat_shipping_paise":           {kind: kindInt, minInt: 0},
	"free_shipping_threshold_paise": {kind: kindInt, minInt: 0},
	"dispatch_days_min":             {kind: kindInt, minInt: 0},
	"dispatch_days_max":             {kind: kindInt, minInt: 0},
	"accepting_orders":              {kind: kindBool},
	"shop_announcement":             {kind: kindText, maxLen: 160},
	// Costing inputs for the admin product form. Private: ShopConfig below
	// does not carry them.
	"electricity_rate_per_kwh_paise": {kind: kindInt, minInt: 0, allowEmpty: true},
	"printer_power_watts":            {kind: kindInt, minInt: 0, allowEmpty: true},
}

// vpaRe is deliberately loose. Banks invent handles constantly and a strict
// pattern would reject a valid new one, which is worse than accepting a
// typo the owner can see on the screen.
var vpaRe = regexp.MustCompile(`^[a-zA-Z0-9.\-_]{2,64}@[a-zA-Z][a-zA-Z0-9.\-]{1,32}$`)

type SettingsService struct {
	settings       *repository.SettingsRepo
	onlinePayments bool
}

// SetOnlinePayments records whether PayU is configured, for the public config.
func (s *SettingsService) SetOnlinePayments(on bool) { s.onlinePayments = on }

func NewSettingsService(s *repository.SettingsRepo) *SettingsService {
	return &SettingsService{settings: s}
}

// All returns every known setting, filling in an empty string for a key that
// has no row yet, so the admin form never has to cope with a missing field.
func (s *SettingsService) All(ctx context.Context) (map[string]string, error) {
	stored, err := s.settings.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	out := make(map[string]string, len(settingSpecs))
	for key := range settingSpecs {
		out[key] = stored[key]
	}
	return out, nil
}

// Update validates and upserts a partial map. Unknown keys and bad values are
// both field errors, so the admin screen can mark the offending input.
func (s *SettingsService) Update(ctx context.Context, patch map[string]string) (map[string]string, error) {
	if len(patch) == 0 {
		return nil, NewFieldError(map[string]string{
			"settings": "Send at least one setting to change.",
		})
	}

	fields := map[string]string{}
	clean := make(map[string]string, len(patch))

	for key, raw := range patch {
		spec, ok := settingSpecs[key]
		if !ok {
			fields[key] = "There is no such setting."
			continue
		}
		value, err := normaliseSetting(spec, raw)
		if err != nil {
			fields[key] = err.Error()
			continue
		}
		clean[key] = value
	}

	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	// dispatch_days_min may not exceed dispatch_days_max, including when one
	// side of the pair is already in the table and only the other is being
	// changed. Checking only the patch would let two valid-looking requests
	// leave the shop promising dispatch in -2 days.
	if err := s.checkDispatchWindow(ctx, clean); err != nil {
		return nil, err
	}

	if err := s.settings.Upsert(ctx, clean); err != nil {
		return nil, fmt.Errorf("save settings: %w", err)
	}
	return s.All(ctx)
}

func (s *SettingsService) checkDispatchWindow(ctx context.Context, patch map[string]string) error {
	_, patchingMin := patch["dispatch_days_min"]
	_, patchingMax := patch["dispatch_days_max"]
	if !patchingMin && !patchingMax {
		return nil
	}

	stored, err := s.settings.All(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	merged := make(map[string]string, len(stored)+len(patch))
	for k, v := range stored {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}

	shortest := repository.IntSetting(merged, "dispatch_days_min", 3)
	longest := repository.IntSetting(merged, "dispatch_days_max", 5)
	if shortest > longest {
		return NewFieldError(map[string]string{
			"dispatch_days_max": "The longest dispatch time cannot be shorter than the shortest.",
		})
	}
	return nil
}

// normaliseSetting validates one value and returns it in the canonical form
// that will be stored. Normalising on the way in means every reader can trust
// the table: "+91 98765 43210" becomes "9876543210" once, here, rather than
// in every consumer.
func normaliseSetting(spec settingSpec, raw string) (string, error) {
	value := strings.TrimSpace(raw)

	switch spec.kind {
	case kindInt:
		if value == "" && spec.allowEmpty {
			return "", nil
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return "", errors.New("Enter a whole number.")
		}
		if n < spec.minInt {
			return "", fmt.Errorf("Enter a number of at least %d.", spec.minInt)
		}
		return strconv.Itoa(n), nil

	case kindBool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return "", errors.New("Enter true or false.")
		}
		return strconv.FormatBool(b), nil

	case kindPhone:
		if value == "" {
			return "", nil
		}
		normalised := validator.NormalisePhone(value)
		if !validator.IsPhone(normalised) {
			return "", errors.New(spec.message)
		}
		return normalised, nil

	case kindVPA:
		if value == "" {
			return "", nil
		}
		if !vpaRe.MatchString(value) {
			return "", errors.New(spec.message)
		}
		return value, nil

	default:
		limit := spec.maxLen
		if limit == 0 {
			limit = 500
		}
		if !validator.InRange(value, 0, limit) {
			return "", fmt.Errorf("Keep this under %d characters.", limit)
		}
		return value, nil
	}
}

// ShopConfig is the only settings shape the storefront ever sees. It is an
// explicit struct rather than a filtered map so that adding an internal
// setting cannot leak it by default — a new field has to be written here on
// purpose.
type ShopConfig struct {
	WhatsAppNumber             string `json:"whatsappNumber"`
	UPIVpa                     string `json:"upiVpa"`
	UPIPayeeName               string `json:"upiPayeeName"`
	AcceptingOrders            bool   `json:"acceptingOrders"`
	FlatShippingPaise          int    `json:"flatShippingPaise"`
	FreeShippingThresholdPaise int    `json:"freeShippingThresholdPaise"`
	DispatchDaysMin            int    `json:"dispatchDaysMin"`
	DispatchDaysMax            int    `json:"dispatchDaysMax"`
	// OnlinePayment is whether checkout may offer PayU. It says nothing about
	// the credentials, which never leave the server.
	OnlinePayment bool `json:"onlinePayment"`
}

// PublicConfig backs GET /api/v1/shop-config.
func (s *SettingsService) PublicConfig(ctx context.Context) (*ShopConfig, error) {
	stored, err := s.settings.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	return &ShopConfig{
		WhatsAppNumber:             repository.StringSetting(stored, "whatsapp_number", ""),
		UPIVpa:                     repository.StringSetting(stored, "upi_vpa", ""),
		UPIPayeeName:               repository.StringSetting(stored, "upi_payee_name", ""),
		AcceptingOrders:            repository.BoolSetting(stored, "accepting_orders", true),
		FlatShippingPaise:          repository.IntSetting(stored, "flat_shipping_paise", fallbackShipping),
		FreeShippingThresholdPaise: repository.IntSetting(stored, "free_shipping_threshold_paise", fallbackFreeOver),
		DispatchDaysMin:            repository.IntSetting(stored, "dispatch_days_min", 3),
		DispatchDaysMax:            repository.IntSetting(stored, "dispatch_days_max", fallbackDispatch),
		OnlinePayment:              s.onlinePayments,
	}, nil
}
