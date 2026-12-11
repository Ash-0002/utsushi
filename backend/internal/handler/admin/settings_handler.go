package admin

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type SettingsHandler struct {
	base
	svc *service.SettingsService
}

func NewSettingsHandler(s *service.SettingsService, l *slog.Logger) *SettingsHandler {
	return &SettingsHandler{base: base{log: l}, svc: s}
}

func (h *SettingsHandler) Get(c *gin.Context) {
	settings, err := h.svc.All(c.Request.Context())
	if err != nil {
		h.fail(c, "get settings", err)
		return
	}
	response.OK(c, settings)
}

// Put upserts a partial map. An unknown key is a 422 and nothing is written:
// a typo must not create a dead setting that no code will ever read, and a
// half-applied batch would be worse than a rejected one.
//
// Values arrive as JSON scalars of whatever type the form felt like sending —
// `"true"`, `true`, `6000`, `"6000"` — and are flattened to the strings the
// settings table stores. The service then validates each one against the key
// it belongs to.
func (h *SettingsHandler) Put(c *gin.Context) {
	var raw map[string]json.RawMessage
	if err := c.ShouldBindJSON(&raw); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	patch := make(map[string]string, len(raw))
	bad := map[string]string{}
	for key, value := range raw {
		flat, ok := flattenScalar(value)
		if !ok {
			bad[key] = "A setting must be a string, a number or true/false."
			continue
		}
		patch[key] = flat
	}
	if len(bad) > 0 {
		response.ValidationFailed(c, bad)
		return
	}

	settings, err := h.svc.Update(c.Request.Context(), patch)
	if err != nil {
		h.fail(c, "update settings", err)
		return
	}
	response.OK(c, settings)
}

// flattenScalar renders a JSON scalar as the text the settings table stores.
// Objects, arrays and null are refused: a setting is one value.
func flattenScalar(raw json.RawMessage) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", false
	}

	switch trimmed[0] {
	case '{', '[':
		return "", false
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", false
		}
		return s, true
	}

	if trimmed == "true" || trimmed == "false" {
		return trimmed, true
	}
	if n, err := strconv.ParseFloat(trimmed, 64); err == nil {
		if n == float64(int64(n)) {
			return strconv.FormatInt(int64(n), 10), true
		}
		return strconv.FormatFloat(n, 'f', -1, 64), true
	}
	return "", false
}
