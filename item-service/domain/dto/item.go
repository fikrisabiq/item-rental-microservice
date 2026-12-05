package dto

import (
	"item-service/constants"
	"mime/multipart"
	"time"

	"github.com/google/uuid"
)

type ItemRequest struct {
	CategoryID  string                 `form:"categoryID" validate:"required,uuid"`
	Code        string                 `form:"code" validate:"required,max=20"`
	Name        string                 `form:"name" validate:"required,max=100"`
	Description string                 `form:"description"`
	PricePerDay int                    `form:"pricePerDay" validate:"required,min=1,max=2147483647"`
	Stock       int                    `form:"stock" validate:"min=0,max=2147483647"`
	Images      []multipart.FileHeader `form:"images" validate:"required,min=1"`
}

type UpdateItemRequest struct {
	CategoryID  string                 `form:"categoryID" validate:"required,uuid"`
	Code        string                 `form:"code" validate:"required,max=20"`
	Name        string                 `form:"name" validate:"required,max=100"`
	Description string                 `form:"description"`
	PricePerDay int                    `form:"pricePerDay" validate:"required,min=1,max=2147483647"`
	Stock       *int                   `form:"stock" validate:"omitempty,min=0,max=2147483647"`
	Status      string                 `form:"status"`
	Images      []multipart.FileHeader `form:"images"`
}

type UpdateItemStatusRequest struct {
	ItemIDs []string                 `json:"itemIDs" validate:"required,min=1,max=100,dive,uuid"`
	Status  constants.ItemStatusName `json:"status" validate:"required,oneof=Available Rented Maintenance"`
}

type ItemStockAdjustment struct {
	ItemID   string `json:"itemID" validate:"required,uuid"`
	Quantity int    `json:"quantity" validate:"required,min=1,max=2147483647"`
}

type AdjustItemStockRequest struct {
	IdempotencyKey string                `json:"idempotencyKey,omitempty" validate:"omitempty,max=128"`
	Action         string                `json:"action" validate:"required,oneof=deduct restore"`
	Items          []ItemStockAdjustment `json:"items" validate:"required,min=1,max=100,dive"`
}

type ItemCategorySummary struct {
	UUID uuid.UUID `json:"uuid"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

type ItemResponse struct {
	UUID        uuid.UUID                `json:"uuid"`
	Code        string                   `json:"code"`
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	PricePerDay int                      `json:"pricePerDay"`
	Stock       int                      `json:"stock"`
	Status      constants.ItemStatusName `json:"status"`
	Category    *ItemCategorySummary     `json:"category,omitempty"`
	Images      []string                 `json:"images"`
	CreatedAt   *time.Time               `json:"createdAt,omitempty"`
	UpdatedAt   *time.Time               `json:"updatedAt,omitempty"`
}

type ItemRequestParam struct {
	Page         int     `form:"page" validate:"required,min=1"`
	Limit        int     `form:"limit" validate:"required,min=1,max=100"`
	CategoryUUID *string `form:"categoryUUID"`
	Search       *string `form:"search"`
	SortColumn   *string `form:"sortColumn"`
	SortOrder    *string `form:"sortOrder"`
}
