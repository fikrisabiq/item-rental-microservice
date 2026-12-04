package services

import (
	"context"
	"errors"
	errItem "item-service/constants/error/item"
	"item-service/domain/dto"
	"math"
	"testing"

	"github.com/google/uuid"
)

func TestAdjustStockOverflowGuard(t *testing.T) {
	svc := &ItemService{}
	itemID := uuid.New().String()

	err := svc.AdjustStock(context.Background(), &dto.AdjustItemStockRequest{
		Action: "deduct",
		Items: []dto.ItemStockAdjustment{
			{ItemID: itemID, Quantity: math.MaxInt32},
			{ItemID: itemID, Quantity: 1},
		},
	})
	if !errors.Is(err, errItem.ErrItemInvalidQuantity) {
		t.Fatalf("expected ErrItemInvalidQuantity on int32 overflow, got %v", err)
	}

	err = svc.AdjustStock(context.Background(), &dto.AdjustItemStockRequest{
		Action: "deduct",
		Items: []dto.ItemStockAdjustment{
			{ItemID: itemID, Quantity: math.MaxInt32 + 1},
		},
	})
	if !errors.Is(err, errItem.ErrItemInvalidQuantity) {
		t.Fatalf("expected ErrItemInvalidQuantity for quantity > MaxInt32, got %v", err)
	}
}
