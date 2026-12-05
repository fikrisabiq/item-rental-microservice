package error

import (
	"errors"
	"slices"

	errPayment "payment-service/constants/error/payment"
)

var allErrors = slices.Concat(GeneralErrors, errPayment.PaymentErrors)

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
