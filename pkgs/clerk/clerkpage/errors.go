package clerkpage

import "errors"

var (
	ErrInvalidKey      = errors.New("it must be the publishable key in Clerk's dashboard, which starts with pk_")
	ErrAnotherInstance = errors.New("the publishable key belongs to another Clerk instance")
)
