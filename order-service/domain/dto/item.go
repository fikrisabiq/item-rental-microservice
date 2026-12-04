package dto

import "order-service/constants"

type UpdateItemStatusRequest struct {
	ItemIDs []string                   `json:"itemIDs"`
	Status  constants.ItemStatusString `json:"status"`
}

type ItemStockAdjustment struct {
	ItemID   string `json:"itemID"`
	Quantity int    `json:"quantity"`
}

type AdjustItemStockRequest struct {
	Action string                `json:"action"`
	Items  []ItemStockAdjustment `json:"items"`
}
