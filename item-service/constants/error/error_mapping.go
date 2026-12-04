package error

import (
	"errors"
	errCategory "item-service/constants/error/category"
	errItem "item-service/constants/error/item"
)

func ErrMapping(err error) bool {
	if err == nil {
		return false
	}

	var (
		generalErrors  = GeneralErrors
		categoryErrors = errCategory.CategoryErrors
		itemErrors     = errItem.ItemErrors
	)

	allErrors := make([]error, 0, len(generalErrors)+len(categoryErrors)+len(itemErrors))
	allErrors = append(allErrors, generalErrors...)
	allErrors = append(allErrors, categoryErrors...)
	allErrors = append(allErrors, itemErrors...)

	for _, item := range allErrors {
		if errors.Is(err, item) || err.Error() == item.Error() {
			return true
		}
	}

	return false
}
