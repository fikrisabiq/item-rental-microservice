package dto

import (
	"github.com/google/uuid"
	"order-service/constants"
	"time"
)

type OrderRequest struct {
	ItemIDs    []string `json:"itemIDs" validate:"required,min=1,max=100,dive,uuid"`
	RentalDays int      `json:"rentalDays" validate:"omitempty,min=1,max=365"`
}

type OrderRequestParam struct {
	Page       int     `form:"page" validate:"required,min=1"`
	Limit      int     `form:"limit" validate:"required,min=1,max=100"`
	SortColumn *string `form:"sortColumn"`
	SortOrder  *string `form:"sortOrder"`
}

type OrderResponse struct {
	UUID        uuid.UUID                   `json:"uuid"`
	Code        string                      `json:"code"`
	UserName    string                      `json:"userName"`
	Amount      float64                     `json:"amount"`
	Status      constants.OrderStatusString `json:"status"`
	PaymentLink string                      `json:"paymentLink,omitempty"`
	OrderDate   time.Time                   `json:"orderDate"`
	CreatedAt   time.Time                   `json:"createdAt"`
	UpdatedAt   time.Time                   `json:"updatedAt"`
}

type OrderByUserIDResponse struct {
	UUID        uuid.UUID                   `json:"uuid"`
	Code        string                      `json:"code"`
	Amount      string                      `json:"amount"`
	Status      constants.OrderStatusString `json:"status"`
	OrderDate   string                      `json:"orderDate"`
	PaymentLink string                      `json:"paymentLink"`
	InvoiceLink *string                     `json:"invoiceLink"`
}
