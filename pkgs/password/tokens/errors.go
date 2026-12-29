package tokens

import "errors"

var ErrInvalidToken = errors.New("invalid access token")

func (invalid InvalidSetting) Error() string {
	return invalid.Name + ": " + invalid.Err.Error()
}

func (invalid InvalidSetting) Unwrap() error {
	return invalid.Err
}
