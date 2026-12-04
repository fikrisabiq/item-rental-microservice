package dto

type ItemStockAdjustment struct {
	ItemID   string `json:"itemID"`
	Quantity int    `json:"quantity"`
}

type AdjustItemStockRequest struct {
	Action string                `json:"action"`
	Items  []ItemStockAdjustment `json:"items"`
}
