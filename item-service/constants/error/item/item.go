package error

import "errors"

var (
	ErrItemNotFound          = errors.New("item not found")
	ErrItemCodeExists        = errors.New("item code already exists")
	ErrItemInvalidStatus     = errors.New("invalid item status")
	ErrItemInsufficientStock = errors.New("item stock is insufficient")
)

var ItemErrors = []error{
	ErrItemNotFound,
	ErrItemCodeExists,
	ErrItemInvalidStatus,
	ErrItemInsufficientStock,
}
