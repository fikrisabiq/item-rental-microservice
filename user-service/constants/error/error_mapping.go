package error

import (
	"errors"
	"slices"
)

var allErrors = slices.Concat(GeneralErrors, UserErrors)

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
