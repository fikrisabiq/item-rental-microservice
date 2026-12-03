package error

import (
	errCategory "item-service/constants/error/category"
	errItem "item-service/constants/error/item"
)

func ErrMapping(err error) bool {
	var (
		generalErrors  = GeneralErrors
		categoryErrors = errCategory.CategoryErrors
		itemErrors     = errItem.ItemErrors
	)

	allErrors := make([]error, 0)
	allErrors = append(allErrors, generalErrors...)
	allErrors = append(allErrors, categoryErrors...)
	allErrors = append(allErrors, itemErrors...)

	for _, item := range allErrors {
		if err.Error() == item.Error() {
			return true
		}
	}

	return false
}
