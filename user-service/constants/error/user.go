package error

import "errors"

var (
	ErrUserNotFound         = errors.New("user not found")
	ErrPasswordIncorrect    = errors.New("password incorrect")
	ErrInvalidCredentials   = errors.New("invalid username or password")
	ErrUsernameExist        = errors.New("username already exist")
	ErrEmailExist           = errors.New("email already exist")
	ErrPasswordDoesNotMatch = errors.New("password does not match")
	ErrPasswordTooLong      = errors.New("password exceeds maximum length of 72 bytes")
)

var UserErrors = []error{
	ErrUserNotFound,
	ErrPasswordIncorrect,
	ErrInvalidCredentials,
	ErrUsernameExist,
	ErrEmailExist,
	ErrPasswordDoesNotMatch,
	ErrPasswordTooLong,
}
