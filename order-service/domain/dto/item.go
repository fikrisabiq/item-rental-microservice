package dto

type ItemStockAdjustment struct {
	ItemID   string `json:"itemID"`
	Quantity int    `json:"quantity"`
}

type AdjustItemStockRequest struct {
	IdempotencyKey string                `json:"idempotencyKey,omitempty"`
	Action         string                `json:"action"`
	Items          []ItemStockAdjustment `json:"items"`
}
