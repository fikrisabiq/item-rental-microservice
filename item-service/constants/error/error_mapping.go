package error

import (
	"errors"
	"slices"

	errCategory "item-service/constants/error/category"
	errItem "item-service/constants/error/item"
)

var allErrors = slices.Concat(GeneralErrors, errCategory.CategoryErrors, errItem.ItemErrors)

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
