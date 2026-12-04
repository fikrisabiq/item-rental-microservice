package services

import "testing"

func TestValidateStatusCodeConsistency(t *testing.T) {
	tests := []struct {
		name              string
		statusCode        string
		transactionStatus string
		fraudStatus       string
		want              bool
	}{
		{"valid settlement 200", "200", "settlement", "", true},
		{"tampered pending 201 as settlement", "201", "settlement", "", false},
		{"tampered expire 407 as settlement", "407", "settlement", "", false},
		{"tampered deny 202 as settlement", "202", "settlement", "", false},
		{"valid pending 201", "201", "pending", "", true},
		{"invalid pending 200", "200", "pending", "", false},
		{"valid capture accept 200", "200", "capture", "accept", true},
		{"tampered capture accept 201", "201", "capture", "accept", false},
		{"valid capture deny 202", "202", "capture", "deny", true},
		{"tampered capture deny 200", "200", "capture", "deny", false},
		{"valid expire 407", "407", "expire", "", true},
		{"valid expire 202", "202", "expire", "", true},
		{"invalid expire 200", "200", "expire", "", false},
		{"valid cancel 200", "200", "cancel", "", true},
		{"valid deny 202", "202", "deny", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateStatusCodeConsistency(tc.statusCode, tc.transactionStatus, tc.fraudStatus); got != tc.want {
				t.Fatalf("validateStatusCodeConsistency(%q, %q, %q) = %v, want %v",
					tc.statusCode, tc.transactionStatus, tc.fraudStatus, got, tc.want)
			}
		})
	}
}

func TestParsePositiveAmount(t *testing.T) {
	tests := []struct {
		raw  string
		want bool
	}{
		{"100000.00", true},
		{"0.01", true},
		{"0", false},
		{"-100", false},
		{"NaN", false},
		{"Inf", false},
		{"+Inf", false},
		{"invalid", false},
	}

	for _, tc := range tests {
		if _, ok := parsePositiveAmount(tc.raw); ok != tc.want {
			t.Fatalf("parsePositiveAmount(%q) ok=%v, want %v", tc.raw, ok, tc.want)
		}
	}
}
