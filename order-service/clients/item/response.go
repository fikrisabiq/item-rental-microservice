package clients

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// FlexiblePrice decodes item-service pricePerDay whether returned as a JSON number
// or a formatted Rupiah string (e.g. "Rp. 50.000").
type FlexiblePrice float64

func (p *FlexiblePrice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*p = 0
		return nil
	}

	var num float64
	if err := json.Unmarshal(trimmed, &num); err == nil {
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
		cleaned = strings.ReplaceAll(cleaned, ".", "")
		cleaned = strings.ReplaceAll(cleaned, ",", "")
	} else if parsed, err := strconv.ParseFloat(cleaned, 64); err == nil {
		*p = FlexiblePrice(parsed)
		return nil
	} else {
		cleaned = strings.ReplaceAll(cleaned, ".", "")
		cleaned = strings.ReplaceAll(cleaned, ",", "")
	}

	parsed, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return fmt.Errorf("invalid pricePerDay string %q: %w", str, err)
	}

	*p = FlexiblePrice(parsed)
	return nil
}

func (p FlexiblePrice) Float64() float64 {
	return float64(p)
}

type ItemResponse struct {
	Code    int      `json:"code,omitempty"`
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
