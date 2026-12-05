package clients

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	reDotThousands   = regexp.MustCompile(`^[+-]?\d{1,3}(\.\d{3})+$`)
	reCommaThousands = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+$`)
)

// FlexiblePrice decodes item-service pricePerDay whether returned as a JSON number
// or a formatted Rupiah string (e.g. "Rp. 50.000" or "Rp. 50.000,00").
type FlexiblePrice float64

func (p *FlexiblePrice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*p = 0
		return nil
	}

	var num float64
	if err := json.Unmarshal(trimmed, &num); err == nil {
		if math.IsNaN(num) || math.IsInf(num, 0) {
			return fmt.Errorf("invalid non-finite pricePerDay value")
		}
		*p = FlexiblePrice(num)
		return nil
	}

	var str string
	if err := json.Unmarshal(trimmed, &str); err != nil {
		return fmt.Errorf("invalid pricePerDay value: %w", err)
	}

	cleaned := strings.TrimSpace(str)
	if cleaned == "" {
		*p = 0
		return nil
	}

	lower := strings.ToLower(cleaned)
	hasRupiahPrefix := strings.HasPrefix(lower, "rp")
	if hasRupiahPrefix {
		cleaned = strings.TrimSpace(cleaned[2:])
		cleaned = strings.TrimPrefix(cleaned, ".")
		cleaned = strings.TrimSpace(cleaned)
	}

	cleaned = strings.ReplaceAll(cleaned, " ", "")

	normalized, err := normalizeLocalizedNumber(cleaned, hasRupiahPrefix)
	if err != nil {
		return fmt.Errorf("invalid pricePerDay string %q: %w", str, err)
	}

	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return fmt.Errorf("invalid pricePerDay string %q", str)
	}

	*p = FlexiblePrice(parsed)
	return nil
}

func normalizeLocalizedNumber(s string, idLocale bool) (string, error) {
	if s == "" {
		return "", fmt.Errorf("empty numeric string")
	}

	lastDot := strings.LastIndexByte(s, '.')
	lastComma := strings.LastIndexByte(s, ',')

	switch {
	case lastDot != -1 && lastComma != -1:
		// Both separators present: whichever appears last is the decimal separator.
		if lastComma > lastDot {
			// Indonesian/European format: e.g. "50.000,00" -> "50000.00"
			s = strings.ReplaceAll(s, ".", "")
			s = strings.Replace(s, ",", ".", 1)
		} else {
			// US format: e.g. "50,000.00" -> "50000.00"
			s = strings.ReplaceAll(s, ",", "")
		}
	case lastDot != -1:
		if idLocale || reDotThousands.MatchString(s) {
			s = strings.ReplaceAll(s, ".", "")
		}
	case lastComma != -1:
		if reCommaThousands.MatchString(s) && !idLocale {
			s = strings.ReplaceAll(s, ",", "")
		} else {
			s = strings.Replace(s, ",", ".", 1)
		}
	}

	return s, nil
}

func (p FlexiblePrice) Float64() float64 {
	return float64(p)
}

type ItemResponse struct {
	Status  string   `json:"status"`
	Message any      `json:"message"`
	Data    ItemData `json:"data"`
}

type ItemCategorySummary struct {
	UUID uuid.UUID `json:"uuid"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

type ItemData struct {
	UUID        uuid.UUID            `json:"uuid"`
	Code        string               `json:"code"`
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	PricePerDay FlexiblePrice        `json:"pricePerDay"`
	Stock       int                  `json:"stock"`
	Status      string               `json:"status"`
	Category    *ItemCategorySummary `json:"category,omitempty"`
	Images      []string             `json:"images"`
	CreatedAt   *time.Time           `json:"createdAt,omitempty"`
	UpdatedAt   *time.Time           `json:"updatedAt,omitempty"`
}
