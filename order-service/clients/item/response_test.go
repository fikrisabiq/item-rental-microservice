package clients

import (
	"encoding/json"
	"testing"
)

func TestFlexiblePriceUnmarshalJSON(t *testing.T) {
	validCases := []struct {
		name string
		raw  string
		want float64
	}{
		{"integer", `50000`, 50000},
		{"decimal float", `50000.5`, 50000.5},
		{"plain string", `"50000"`, 50000},
		{"rupiah thousands", `"Rp. 50.000"`, 50000},
		{"rupiah with zero cents", `"Rp. 50.000,00"`, 50000},
		{"rupiah with cents", `"Rp 50.000,50"`, 50000.5},
		{"dot thousands without prefix", `"50.000"`, 50000},
		{"multi-group dot thousands", `"1.250.000"`, 1250000},
		{"us format with cents", `"50,000.75"`, 50000.75},
		{"null", `null`, 0},
		{"empty string", `""`, 0},
	}

	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			var p FlexiblePrice
			if err := json.Unmarshal([]byte(tc.raw), &p); err != nil {
				t.Fatalf("Unmarshal(%s) unexpected error: %v", tc.raw, err)
			}
			if p.Float64() != tc.want {
				t.Fatalf("Unmarshal(%s) = %v, want %v", tc.raw, p.Float64(), tc.want)
			}
		})
	}

	invalidCases := []string{`"NaN"`, `"+Inf"`, `"-Inf"`, `"Inf"`, `"abc"`}
	for _, raw := range invalidCases {
		t.Run("reject_"+raw, func(t *testing.T) {
			var p FlexiblePrice
			if err := json.Unmarshal([]byte(raw), &p); err == nil {
				t.Fatalf("Unmarshal(%s) expected error, got %v", raw, p)
			}
		})
	}
}
