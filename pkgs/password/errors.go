package password

import "errors"

var (
	ErrInvalidSettings = errors.New("invalid password sign-in settings")
	ErrInvalidHash     = errors.New("not a password hash that fibril can read")
)

func (invalid InvalidSetting) Error() string {
	return invalid.Name + ": " + invalid.Err.Error()
}

func (invalid InvalidSetting) Unwrap() error {
	return invalid.Err
}
