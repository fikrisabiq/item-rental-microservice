package kafka

import (
	"encoding/json"
	"errors"
	"fmt"
	errOrder "order-service/constants/error/order"
	"testing"
	"time"
)

func TestIsPermanentMessageError(t *testing.T) {
	_, timeErr := time.Parse(time.RFC3339, "not-a-time")
	var v struct{ N int }
	syntaxErr := json.Unmarshal([]byte("{bad"), &v)

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"json syntax error", syntaxErr, true},
		{"time parse error", timeErr, true},
		{"wrapped invalid kafka payload", fmt.Errorf("%w: invalid UUID length", errOrder.ErrInvalidKafkaPayload), true},
		{"invalid uuid", errOrder.ErrInvalidUUID, true},
		{"order not found", errOrder.ErrOrderNotFound, true},
		{"item out of stock", errOrder.ErrItemOutOfStock, false},
		{"item not available", errOrder.ErrItemNotAvailable, false},
		{"item not found", errOrder.ErrItemNotFound, false},
		{"transient db/network error", errors.New("connection refused"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPermanentMessageError(tc.err); got != tc.want {
				t.Fatalf("isPermanentMessageError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
