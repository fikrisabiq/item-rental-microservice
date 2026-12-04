package error

import (
	"errors"
	"slices"
)

func ErrMapping(err error) bool {
	if err == nil {
		return false
	}

	allErrors := slices.Concat(GeneralErrors, UserErrors)

	for _, item := range allErrors {
		if errors.Is(err, item) || err.Error() == item.Error() {
			return true
		}
	}
	return false
}
