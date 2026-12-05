package dto

import (
	"github.com/google/uuid"
	"payment-service/constants"
	"time"
)

type PaymentRequest struct {
	PaymentLink    string          `json:"-"`
	UserID         *uuid.UUID      `json:"-"`
	OrderID        string          `json:"orderID" validate:"required,uuid"`
	ExpiredAt      time.Time       `json:"expiredAt" validate:"required"`
	Amount         float64         `json:"amount" validate:"required,gt=0"`
	Description    *string         `json:"description"`
	CustomerDetail *CustomerDetail `json:"customerDetail" validate:"required"`
	ItemDetails    []ItemDetail    `json:"itemDetails" validate:"required,min=1,dive"`
}

type CustomerDetail struct {
	Name  string `json:"name" validate:"required"`
	Email string `json:"email" validate:"required,email"`
	Phone string `json:"phone" validate:"required"`
}

type ItemDetail struct {
	ID       string  `json:"id" validate:"required"`
	Amount   float64 `json:"amount" validate:"required,gt=0"`
	Name     string  `json:"name" validate:"required"`
	Quantity int     `json:"quantity" validate:"required,gt=0"`
}

type PaymentRequestParam struct {
	Page       int     `form:"page" validate:"required,min=1"`
	Limit      int     `form:"limit" validate:"required,min=1,max=100"`
	SortColumn *string `form:"sortColumn"`
	SortOrder  *string `form:"sortOrder"`
}

type UpdatePaymentRequest struct {
	TransactionID *string                  `json:"transactionID"`
	Status        *constants.PaymentStatus `json:"status"`
	PaymentLink   *string                  `json:"paymentLink,omitempty"`
	PaidAt        *time.Time               `json:"paidAt"`
	VANumber      *string                  `json:"vaNumber"`
	Bank          *string                  `json:"bank"`
	InvoiceLink   *string                  `json:"invoiceLink,omitempty"`
	Acquirer      *string                  `json:"acquirer"`
}

type PaymentResponse struct {
	UUID          uuid.UUID                     `json:"uuid"`
	OrderID       uuid.UUID                     `json:"orderID"`
	Amount        float64                       `json:"amount"`
	Status        constants.PaymentStatusString `json:"status"`
	PaymentLink   string                        `json:"paymentLink"`
	InvoiceLink   *string                       `json:"invoiceLink,omitempty"`
	TransactionID *string                       `json:"transactionID,omitempty"`
	VANumber      *string                       `json:"vaNumber,omitempty"`
	Bank          *string                       `json:"bank,omitempty"`
	Acquirer      *string                       `json:"acquirer,omitempty"`
	Description   *string                       `json:"description"`
	PaidAt        *time.Time                    `json:"paidAt,omitempty"`
	ExpiredAt     *time.Time                    `json:"expiredAt"`
	CreatedAt     *time.Time                    `json:"createdAt"`
	UpdatedAt     *time.Time                    `json:"updatedAt"`
}

type Webhook struct {
	VANumbers         []VANumber                    `json:"va_numbers"`
	TransactionTime   string                        `json:"transaction_time"`
	TransactionStatus constants.PaymentStatusString `json:"transaction_status"`
	TransactionID     string                        `json:"transaction_id"`
	StatusMessage     string                        `json:"status_message"`
	StatusCode        string                        `json:"status_code"`
	SignatureKey      string                        `json:"signature_key"`
	SettlementTime    string                        `json:"settlement_time"`
	PaymentType       string                        `json:"payment_type"`
	PaymentAmount     []PaymentAmount               `json:"payment_amount"`
	OrderID           string                        `json:"order_id"`
	MerchantID        string                        `json:"merchant_id"`
	GrossAmount       string                        `json:"gross_amount"`
	FraudStatus       string                        `json:"fraud_status"`
	Currency          string                        `json:"currency"`
	Acquirer          *string                       `json:"acquirer"`
}

type VANumber struct {
	VaNumber string `json:"va_number"`
	Bank     string `json:"bank"`
}

type PaymentAmount struct {
	PaidAt *string `json:"paid_at"`
	Amount *string `json:"amount"`
}
