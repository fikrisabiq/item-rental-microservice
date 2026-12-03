package error

import "errors"

var (
	ErrCategoryNotFound   = errors.New("category not found")
	ErrCategoryCodeExists = errors.New("category code already exists")
	ErrCategoryHasItems   = errors.New("category cannot be deleted because it still has items")
)

var CategoryErrors = []error{
	ErrCategoryNotFound,
	ErrCategoryCodeExists,
	ErrCategoryHasItems,
}
