package error

import (
	"errors"
	errPayment "payment-service/constants/error/payment"
)

func ErrMapping(err error) bool {
	if err == nil {
		return false
	}

	var (
		generalErrors = GeneralErrors
		paymentErrors = errPayment.PaymentErrors
	)

	allErrors := make([]error, 0, len(generalErrors)+len(paymentErrors))
	allErrors = append(allErrors, generalErrors...)
	allErrors = append(allErrors, paymentErrors...)

	for _, item := range allErrors {
		if errors.Is(err, item) || err.Error() == item.Error() {
			return true
		}
	}

	return false
}
