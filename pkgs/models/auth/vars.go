package auth

var (
	ErrWrongCredentials = FieldError{Message: "Wrong email or password."}
	ErrWrongPassword    = FieldError{Field: "currentPassword", Message: "That isn't your current password."}
	ErrInvalidReset     = FieldError{Field: "token", Message: "This link was already used or has expired. Ask for a new one."}
	ErrInvalidEmail     = FieldError{Field: "email", Message: "Enter one email address, such as ada@example.com."}
	ErrEmailTaken       = FieldError{Field: "email", Message: "This email already has an account. Sign in, or reset your password."}
)
