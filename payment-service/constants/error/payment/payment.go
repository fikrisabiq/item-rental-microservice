package error

import "errors"

var (
	ErrPaymentNotFound      = errors.New("payment not found")
	ErrPaymentAlreadyExists = errors.New("payment for this order already exists")
	ErrExpireAtInvalid      = errors.New("expired time must be greater than current time")
	ErrInvalidSignature     = errors.New("invalid webhook signature")
	ErrInvalidPaymentStatus = errors.New("invalid payment status")
	ErrAmountMismatch       = errors.New("payment amount mismatch")
)

var PaymentErrors = []error{
	ErrPaymentNotFound,
	ErrPaymentAlreadyExists,
	ErrExpireAtInvalid,
	ErrInvalidSignature,
	ErrInvalidPaymentStatus,
	ErrAmountMismatch,
}
