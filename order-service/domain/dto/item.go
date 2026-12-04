package dto

import "order-service/constants"

type UpdateItemStatusRequest struct {
	ItemIDs []string                   `json:"itemIDs"`
	Status  constants.ItemStatusString `json:"status"`
}
