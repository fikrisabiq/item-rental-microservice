package error

import "errors"

var (
	ErrItemNotFound          = errors.New("item not found")
	ErrItemCodeExists        = errors.New("item code already exists")
	ErrItemInvalidStatus     = errors.New("invalid item status")
	ErrItemInsufficientStock  = errors.New("item stock is insufficient")
	ErrItemNotAvailable       = errors.New("item is not available")
	ErrItemInvalidQuantity    = errors.New("item quantity must be greater than zero")
	ErrIdempotencyKeyConflict = errors.New("idempotency key already used with different request")
)

var ItemErrors = []error{
	ErrItemNotFound,
	ErrItemCodeExists,
	ErrItemInvalidStatus,
	ErrItemInsufficientStock,
	ErrItemNotAvailable,
	ErrItemInvalidQuantity,
	ErrIdempotencyKeyConflict,
}
