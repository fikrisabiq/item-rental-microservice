package services

import "testing"

func TestRegistryGetPaymentReturnsSingleton(t *testing.T) {
	reg := NewServiceRegistry(nil, nil, nil, nil)
	first := reg.GetPayment()
	second := reg.GetPayment()
	if first == nil {
		t.Fatal("expected non-nil payment service")
	}
	if first != second {
		t.Fatal("expected GetPayment() to return the same singleton instance across calls")
	}
}
