package repositories

import "testing"

func TestStockAdjustmentPayloadHash(t *testing.T) {
	h1 := stockAdjustmentPayloadHash("deduct", map[string]int{"b": 2, "a": 1})
	h2 := stockAdjustmentPayloadHash("deduct", map[string]int{"a": 1, "b": 2})
	if h1 != h2 {
		t.Fatalf("expected deterministic hash regardless of map order: %s != %s", h1, h2)
	}

	hRestore := stockAdjustmentPayloadHash("restore", map[string]int{"a": 1, "b": 2})
	if h1 == hRestore {
		t.Fatal("expected different hash for different action")
	}

	hQty := stockAdjustmentPayloadHash("deduct", map[string]int{"a": 2, "b": 2})
	if h1 == hQty {
		t.Fatal("expected different hash for different quantity")
	}
}
