package user

import "errors"

var (
	ErrEmailExists  = errors.New("email already exists")
	ErrUserNotFound = errors.New("user not found")

	// The user already has another account of the same provider.
	ErrProviderAlreadyLinked = errors.New("user already linked to this provider")
)
