package error

import (
	"errors"
	"slices"

	errOrder "order-service/constants/error/order"
)

var allErrors = slices.Concat(GeneralErrors, errOrder.OrderErrors)

func ErrMapping(err error) bool {
	if err == nil {
		return false
	}

	for _, item := range allErrors {
		if errors.Is(err, item) || err.Error() == item.Error() {
			return true
		}
	}

	return false
}
