package models

func (refused BadRequest) Error() string {
	return refused.Cause.Error()
}

func (refused BadRequest) Unwrap() error {
	return refused.Cause
}
