package error

import (
	"slices"
)

func ErrMapping(err error) bool {
	allErrors := slices.Concat(GeneralErrors, UserErrors)

	for _, item := range allErrors {
		if err.Error() == item.Error() {
			return true
		}
	}
	return false
}
