package error

import (
	"errors"
	errOrder "order-service/constants/error/order"
)

func ErrMapping(err error) bool {
	if err == nil {
		return false
	}

	allErrors := make([]error, 0, len(GeneralErrors)+len(errOrder.OrderErrors))
	allErrors = append(allErrors, GeneralErrors...)
	allErrors = append(allErrors, errOrder.OrderErrors...)

	for _, item := range allErrors {
		if errors.Is(err, item) || err.Error() == item.Error() {
			return true
		}
	}

	return false
}
