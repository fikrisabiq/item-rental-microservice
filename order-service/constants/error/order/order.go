package error

import "errors"

var (
	ErrOrderNotFound       = errors.New("order not found")
	ErrItemNotFound        = errors.New("item not found")
	ErrItemNotAvailable    = errors.New("item is not available for rent")
	ErrItemOutOfStock      = errors.New("item is out of stock")
	ErrInvalidUUID         = errors.New("invalid uuid")
	ErrInvalidKafkaPayload = errors.New("invalid kafka payload")
)

var OrderErrors = []error{
	ErrOrderNotFound,
	ErrItemNotFound,
	ErrItemNotAvailable,
	ErrItemOutOfStock,
	ErrInvalidUUID,
	ErrInvalidKafkaPayload,
}
