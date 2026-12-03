package error

import "errors"

var (
	ErrInternalServerError = errors.New("internal server error")
	ErrSQLError            = errors.New("database server failed to execute query")
	ErrTooManyRequests     = errors.New("too many requests")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrInvalidToken        = errors.New("invalid token")
	ErrInvalidUploadFile   = errors.New("invalid upload file")
	ErrInvalidFileType     = errors.New("invalid file type, only jpeg, png, and webp are allowed")
	ErrSizeTooBig          = errors.New("size too big")
	ErrForbidden           = errors.New("forbidden")
	ErrInvalidUUID         = errors.New("invalid uuid format")
)

var GeneralErrors = []error{
	ErrInternalServerError,
	ErrSQLError,
	ErrTooManyRequests,
	ErrUnauthorized,
	ErrInvalidToken,
	ErrInvalidUploadFile,
	ErrInvalidFileType,
	ErrSizeTooBig,
	ErrForbidden,
	ErrInvalidUUID,
}
