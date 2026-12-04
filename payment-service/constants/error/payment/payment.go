package error

import "errors"

var (
	ErrPaymentNotFound      = errors.New("payment not found")
	ErrExpireAtInvalid      = errors.New("expired time must be greater than current time")
	ErrInvalidSignature     = errors.New("invalid webhook signature")
	ErrInvalidPaymentStatus = errors.New("invalid payment status")
)

var PaymentErrors = []error{
	ErrPaymentNotFound,
	ErrExpireAtInvalid,
	ErrInvalidSignature,
	ErrInvalidPaymentStatus,
}
